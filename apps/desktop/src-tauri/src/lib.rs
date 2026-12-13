mod bridge;
mod chrome;
mod daemon;
mod overlay;
mod rpc;
mod tray;

use tauri::Manager;
use tauri_plugin_log::{Target, TargetKind};

use bridge::Bridge;

/// How long the Hub waits after hiding itself before it re-inserts, so
/// the window the user was in has focus back (Insert again, parent spec).
const INSERT_AGAIN_DELAY: std::time::Duration = std::time::Duration::from_millis(250);

/// The one allow-listed command in front of the Go sidecar (ADR 0008).
/// Unknown methods are refused in Rust, before anything reaches the
/// sidecar; results and errors come back as they always do over Tauri.
#[tauri::command]
async fn hub_call(
    method: String,
    params: Option<serde_json::Value>,
    app: tauri::AppHandle,
    state: tauri::State<'_, Bridge>,
) -> Result<serde_json::Value, bridge::CallError> {
    if !bridge::is_allowed(&method) {
        return Err(bridge::CallError::invalid_request(format!(
            "the Hub cannot call {method}"
        )));
    }
    if method == "history.reinsert" {
        return insert_again(&app, &state, params).await;
    }
    let result = state.call(&method, params).await?;
    if method == "platform.info" {
        return Ok(chrome::with_window_capabilities(
            result,
            chrome::NATIVE_WINDOW_CONTROLS,
        ));
    }
    Ok(result)
}

/// Insert again: hide the Hub so the app the user was in gets focus back,
/// wait a moment, re-insert through the sidecar, and quit the Hub on
/// success, so no WebKit stays resident (parent spec). On failure the Hub
/// shows itself again and the frontend toasts the error.
async fn insert_again(
    app: &tauri::AppHandle,
    state: &tauri::State<'_, Bridge>,
    params: Option<serde_json::Value>,
) -> Result<serde_json::Value, bridge::CallError> {
    if let Some(window) = app.get_webview_window("main") {
        let _ = window.hide();
    }
    tokio::time::sleep(INSERT_AGAIN_DELAY).await;
    match state.call("history.reinsert", params).await {
        Ok(result) => {
            #[cfg(target_os = "windows")]
            {
                // On Windows, Tauri stays resident in the tray for Overlay & tray (ADR 0010).
                log::info!("re-inserted; keeping Hub hidden in tray");
            }
            #[cfg(not(target_os = "windows"))]
            {
                log::info!("re-inserted; quitting the Hub");
                app.exit(0);
            }
            Ok(result)
        }
        Err(e) => {
            log::warn!("re-insert failed: {e}");
            if let Some(window) = app.get_webview_window("main") {
                let _ = window.show();
                let _ = window.set_focus();
            }
            Err(e)
        }
    }
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        // One rotating log file for the Rust side, the frontend and the
        // sidecar's stderr, in the Hub's log directory.
        .plugin(
            tauri_plugin_log::Builder::new()
                .targets([
                    Target::new(TargetKind::Stderr),
                    Target::new(TargetKind::LogDir {
                        file_name: Some("dictation-desktop".into()),
                    }),
                    Target::new(TargetKind::Webview),
                ])
                .max_file_size(512_000)
                .build(),
        )
        // The shell plugin starts the sidecar and nothing else: its
        // capability allows only that binary.
        .plugin(tauri_plugin_shell::init())
        // The clipboard plugin is what Copy, Copy Transcript and other
        // text copies write with: it outlives the Hub window, so a copy
        // survives the Hub quitting.
        .plugin(tauri_plugin_clipboard_manager::init())
        // The close-requested hook lives in the frontend (src/app/window.ts), which
        // flushes pending work and then destroys the window.
        // A second launch brings the open window forward instead of opening another.
        .plugin(tauri_plugin_single_instance::init(|app, args, _cwd| {
            // Launching without --background focuses the Hub window.
            if !args.iter().any(|a| a == "--background") {
                tray::show_hub(app);
            }
        }))
        .invoke_handler(tauri::generate_handler![hub_call])
        .setup(|app| {
            app.manage(tray::TrayState::new());
            app.manage(overlay::OverlayState::new());
            let b = Bridge::new(app.handle().clone());
            app.manage(b);

            #[cfg(target_os = "windows")]
            {
                let start_background = std::env::args().any(|a| a == "--background");
                if start_background {
                    if let Some(win) = app.get_webview_window("main") {
                        let _ = win.hide();
                    }
                }
                daemon::ensure_daemon_running();
                if let Err(e) = tray::init(app.handle()) {
                    log::warn!("failed to initialize system tray: {e}");
                }
                overlay::init(app.handle());
                app.state::<Bridge>().ensure_started();
            }
            Ok(())
        })
        .build(tauri::generate_context!())
        .expect("error while running tauri application")
        .run(|app, event| {
            // The sidecar stops with the Hub (ADR 0008).
            if let tauri::RunEvent::Exit = event {
                app.state::<Bridge>().stop();
            }
        });
}
