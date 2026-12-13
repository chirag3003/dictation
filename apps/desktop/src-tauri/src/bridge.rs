//! Spawns and supervises the Go sidecar (`dictation-hub-bridge`, ADR
//! 0008): calls go over its stdin, answers and pushed events come back on
//! stdout, its stderr goes to the Hub's log file, and a crash restarts it
//! with backoff. While the sidecar is down, waiting and later calls fail
//! with `bridge-unavailable`, which the Hub shows as its own state ("the
//! helper crashed"), distinct from Dictation's background service being
//! down.
use std::collections::HashMap;
use std::sync::atomic::{AtomicBool, AtomicU64, Ordering};
use std::sync::{Arc, Mutex};
use std::time::Duration;

use serde_json::{json, Value};
use tauri::{AppHandle, Emitter};
use tauri_plugin_shell::process::{CommandChild, CommandEvent};
use tauri_plugin_shell::ShellExt;

use crate::rpc::{self, Incoming};

/// The sidecar binary, staged next to the Hub as its external binary
/// (`bundle.externalBin` in tauri.conf.json).
pub const SIDECAR: &str = "dictation-hub-bridge";

/// The Hub event channel Rust pushes sidecar notifications on.
pub const EVENT_CHANNEL: &str = "hub-event";

/// Methods the frontend may call: the Hub contract's method table,
/// mirrored from src/hub/contract.ts. Unknown methods are refused here,
/// before anything reaches the sidecar.
pub const ALLOWED_METHODS: &[&str] = &[
    "platform.info",
    "setup.status",
    "setup.plan",
    "setup.finish",
    "setup.enableExtension",
    "settings.summary",
    "history.list",
    "dictionary.list",
    "dictionary.add",
    "dictionary.edit",
    "dictionary.remove",
    "models.list",
    "models.cleanupList",
    "models.download",
    "models.delete",
    "models.use",
    "models.cleanupDownload",
    "models.cleanupDelete",
    "models.cleanupUse",
    "styles.list",
    "styles.save",
    "styles.add",
    "styles.delete",
    "styles.reset",
    "styles.try",
    "styles.installedApps",
    "history.copy",
    "history.copyTranscript",
    "history.delete",
    "history.reinsert",
    "settings.get",
    "settings.set",
    "settings.setHotkey",
    "settings.startMicTest",
    "settings.micLevel",
    "settings.stopMicTest",
    "providers.page",
    "providers.add",
    "providers.replaceKey",
    "providers.test",
    "providers.remove",
    "providers.models",
    "providers.stagePage",
    "providers.setStage",
    "providers.giveConsent",
];

/// Whether the Hub API lets the frontend call `method`.
pub fn is_allowed(method: &str) -> bool {
    ALLOWED_METHODS.contains(&method)
}

/// How many times a crashed sidecar is restarted before the Hub gives up
/// and stays on `bridge-unavailable`.
pub const MAX_RESTARTS: u32 = 3;

/// The restart backoff: 250ms, 500ms and 1s for the three tries. None
/// when the crash budget is spent.
pub fn restart_delay(restarts: u32) -> Option<Duration> {
    if restarts >= MAX_RESTARTS {
        return None;
    }
    Some(Duration::from_millis(250 << restarts))
}

/// Why a call failed. It reaches the frontend as `{code, message}`, where
/// code is a `HubErrorCode` of the contract (src/hub/api.ts).
#[derive(Debug, Clone, serde::Serialize)]
pub struct CallError {
    pub code: &'static str,
    pub message: String,
}

impl CallError {
    /// The sidecar is not running: the helper crashed or was never
    /// started. Shown as its own state, not as Dictation being down.
    pub fn bridge_unavailable(message: impl Into<String>) -> Self {
        Self {
            code: "bridge-unavailable",
            message: message.into(),
        }
    }

    /// The UI asked for something the Hub API does not allow.
    pub fn invalid_request(message: impl Into<String>) -> Self {
        Self {
            code: "invalid-request",
            message: message.into(),
        }
    }

    /// The sidecar answered with an error; its message is user-presentable.
    pub fn engine(message: impl Into<String>) -> Self {
        Self {
            code: "engine",
            message: message.into(),
        }
    }
}

impl std::fmt::Display for CallError {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        write!(f, "{}: {}", self.code, self.message)
    }
}

impl std::error::Error for CallError {}

const POISONED: &str = "bridge state poisoned";

/// What the waiting caller gets when the sidecar dies or the Hub closes.
const HELPER_DOWN: &str = "The Hub's helper isn't running.";

struct State {
    child: Option<CommandChild>,
    pending: HashMap<u64, tauri::async_runtime::Sender<Result<Value, CallError>>>,
    /// Restarts spent since the sidecar last answered: the crash budget.
    restarts: u32,
    /// The budget is spent; calls fail fast instead of restarting.
    spent: bool,
}

/// The sidecar, behind the one `hub_call` command.
pub struct Bridge {
    inner: Arc<Inner>,
}

struct Inner {
    app: AppHandle,
    state: Mutex<State>,
    next_id: AtomicU64,
    stopping: AtomicBool,
}

impl Bridge {
    pub fn new(app: AppHandle) -> Self {
        Self {
            inner: Arc::new(Inner {
                app,
                state: Mutex::new(State {
                    child: None,
                    pending: HashMap::new(),
                    restarts: 0,
                    spent: false,
                }),
                next_id: AtomicU64::new(1),
                stopping: AtomicBool::new(false),
            }),
        }
    }

    /// Starts the sidecar eagerly if it is not already running (used on
    /// Windows so tray and Overlay events flow immediately in --background).
    pub fn ensure_started(&self) {
        if let Err(e) = start(&self.inner) {
            log::warn!("eager sidecar start failed: {e}");
        }
    }

    /// Makes one call to the sidecar and waits for its answer. A sidecar
    /// that dies fails every waiting call with `bridge-unavailable`.
    pub async fn call(&self, method: &str, params: Option<Value>) -> Result<Value, CallError> {
        if self.inner.state.lock().expect(POISONED).spent {
            return Err(CallError::bridge_unavailable(HELPER_DOWN));
        }
        start(&self.inner)?;
        let id = self.inner.next_id.fetch_add(1, Ordering::SeqCst);
        let (tx, mut rx) = tauri::async_runtime::channel(1);
        let line = rpc::encode_call(id, method, params.as_ref());
        {
            let mut state = self.inner.state.lock().expect(POISONED);
            state.pending.insert(id, tx);
            let Some(child) = state.child.as_mut() else {
                state.pending.remove(&id);
                return Err(CallError::bridge_unavailable(HELPER_DOWN));
            };
            if let Err(e) = child.write(format!("{line}\n").as_bytes()) {
                state.pending.remove(&id);
                return Err(CallError::bridge_unavailable(format!(
                    "writing to the helper: {e}"
                )));
            }
        }
        rx.recv()
            .await
            .unwrap_or(Err(CallError::bridge_unavailable(HELPER_DOWN)))
    }

    /// Stops the sidecar, when the Hub closes.
    pub fn stop(&self) {
        self.inner.stopping.store(true, Ordering::SeqCst);
        let mut state = self.inner.state.lock().expect(POISONED);
        if let Some(child) = state.child.take() {
            let _ = child.kill();
        }
        for (_, tx) in state.pending.drain() {
            let _ = tx.try_send(Err(CallError::bridge_unavailable("The Hub is closing.")));
        }
    }
}

impl Inner {
    /// Handles one stdout line: an answer completes a waiting call, a
    /// notification is forwarded to the frontend's events channel.
    fn on_line(&self, line: &str) {
        match rpc::parse_line(line) {
            Some(Incoming::Response { id, outcome }) => {
                let mut state = self.state.lock().expect(POISONED);
                if outcome.is_ok() {
                    // It answered, so a later crash gets a fresh budget.
                    state.restarts = 0;
                }
                if let Some(tx) = state.pending.remove(&id) {
                    let _ = tx.try_send(outcome.map_err(|e| CallError::engine(e.message)));
                }
            }
            Some(Incoming::Notification { method, params }) => {
                if method == rpc::EVENT_METHOD {
                    let is_overlay = params
                        .get("type")
                        .and_then(Value::as_str)
                        .map(|t| t.starts_with("overlay."))
                        .unwrap_or(false);
                    crate::tray::handle_event(&self.app, &params);
                    if is_overlay {
                        crate::overlay::handle_event(&self.app, &params);
                    } else if let Err(e) = self.app.emit(EVENT_CHANNEL, params) {
                        log::error!("emitting helper event: {e}");
                    }
                }
            }
            None => log::warn!("dropping unparseable helper line: {line}"),
        }
    }
}

/// Starts the sidecar and its reader unless one is running. Missing
/// sidecar binary and all: the Hub opens regardless (ADR 0008), it just
/// shows `bridge-unavailable` on every call.
fn start(inner: &Arc<Inner>) -> Result<(), CallError> {
    let rx = {
        let mut state = inner.state.lock().expect(POISONED);
        if state.child.is_some() {
            return Ok(());
        }
        let cmd = inner
            .app
            .shell()
            .sidecar(SIDECAR)
            .map_err(|e| CallError::bridge_unavailable(format!("finding the helper: {e}")))?;
        let (rx, child) = cmd
            .spawn()
            .map_err(|e| CallError::bridge_unavailable(format!("starting the helper: {e}")))?;
        log::info!("helper started (pid {})", child.pid());
        state.child = Some(child);
        rx
    };
    let inner = Arc::clone(inner);
    tauri::async_runtime::spawn(async move { read(&inner, rx).await });
    Ok(())
}

/// Reads the sidecar until it dies. Stderr lines are logged, so they end
/// up in the Hub's rotating log file with the Rust side's.
async fn read(inner: &Arc<Inner>, mut rx: tauri::async_runtime::Receiver<CommandEvent>) {
    while let Some(event) = rx.recv().await {
        match event {
            CommandEvent::Stdout(line) => inner.on_line(&String::from_utf8_lossy(&line)),
            CommandEvent::Stderr(line) => {
                log::warn!("helper: {}", String::from_utf8_lossy(&line).trim_end())
            }
            CommandEvent::Error(e) => log::error!("helper i/o: {e}"),
            CommandEvent::Terminated(payload) => {
                log::warn!("helper exited: {payload:?}");
                break;
            }
            _ => {}
        }
    }
    on_death(inner);
}

/// The sidecar died: fail everything waiting on it, tell the Hub, and
/// restart it while the crash budget lasts.
fn on_death(inner: &Arc<Inner>) {
    {
        let mut state = inner.state.lock().expect(POISONED);
        state.child = None;
        for (_, tx) in state.pending.drain() {
            let _ = tx.try_send(Err(CallError::bridge_unavailable(HELPER_DOWN)));
        }
    }
    if inner.stopping.load(Ordering::SeqCst) {
        return;
    }
    // The Hub shows the helper-crashed state right away; a restarted
    // sidecar's own state watcher re-syncs it afterwards.
    if let Err(e) = inner.app.emit(
        EVENT_CHANNEL,
        json!({ "type": "engine.status", "connection": "bridge-unavailable" }),
    ) {
        log::error!("emitting engine.status: {e}");
    }
    schedule_restart(inner);
}

/// Schedules one restart with backoff, or spends the crash budget: after
/// MAX_RESTARTS the Hub stays open on `bridge-unavailable`.
fn schedule_restart(inner: &Arc<Inner>) {
    let delay = {
        let mut state = inner.state.lock().expect(POISONED);
        let Some(delay) = restart_delay(state.restarts) else {
            state.spent = true;
            log::error!("helper keeps crashing; leaving the Hub on bridge-unavailable");
            return;
        };
        state.restarts += 1;
        delay
    };
    log::info!("restarting the helper in {delay:?}");
    let inner = Arc::clone(inner);
    std::thread::spawn(move || {
        std::thread::sleep(delay);
        if inner.stopping.load(Ordering::SeqCst) {
            return;
        }
        if let Err(e) = start(&inner) {
            log::error!("restarting the helper: {}", e.message);
            schedule_restart(&inner);
        }
    });
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn only_contract_methods_are_allowed() {
        for method in ALLOWED_METHODS {
            assert!(is_allowed(method), "{method} must be allowed");
        }
        for method in ["history.export", "settings.export", "rpc.methods", "", "platform.Info"] {
            assert!(!is_allowed(method), "{method} must be refused");
        }
    }

    #[test]
    fn restart_backoff_runs_out_after_three_tries() {
        assert_eq!(restart_delay(0), Some(Duration::from_millis(250)));
        assert_eq!(restart_delay(1), Some(Duration::from_millis(500)));
        assert_eq!(restart_delay(2), Some(Duration::from_millis(1000)));
        assert_eq!(restart_delay(3), None);
        assert_eq!(restart_delay(4), None);
    }

    #[test]
    fn call_errors_carry_hub_error_codes() {
        assert_eq!(CallError::bridge_unavailable("x").code, "bridge-unavailable");
        assert_eq!(CallError::invalid_request("x").code, "invalid-request");
        assert_eq!(CallError::engine("x").code, "engine");
    }
}
