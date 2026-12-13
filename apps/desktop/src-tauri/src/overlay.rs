//! Non-activating floating Overlay window on Windows (ADR 0010).
//! Mirrors the GNOME Shell extension's bottom-center Overlay without ever
//! stealing focus from the user's focused App.

use serde_json::Value;
use std::sync::Mutex;
use std::time::{Duration, Instant};
use tauri::{AppHandle, Emitter, Manager, WebviewUrl, WebviewWindowBuilder};

pub const OVERLAY_LABEL: &str = "overlay";
pub const OVERLAY_EVENT_CHANNEL: &str = "overlay-event";
const FLASH_DURATION: Duration = Duration::from_millis(2600);

pub struct OverlayState {
    active: Mutex<bool>,
    flash_until: Mutex<Option<Instant>>,
}

impl OverlayState {
    pub fn new() -> Self {
        Self {
            active: Mutex::new(false),
            flash_until: Mutex::new(None),
        }
    }
}

/// Decides whether the Overlay window should be visible for a given Dictation
/// state (or flash event).
pub fn should_show_for_event(event: &Value) -> Option<bool> {
    let kind = event.get("type").and_then(Value::as_str)?;
    match kind {
        "overlay.state" => {
            let st = event.get("state").and_then(Value::as_str).unwrap_or("idle");
            Some(matches!(st, "listening" | "finishing" | "inserting"))
        }
        "overlay.error" => Some(true),
        _ => None,
    }
}

#[cfg(target_os = "windows")]
pub fn init(app: &AppHandle) {
    if app.get_webview_window(OVERLAY_LABEL).is_some() {
        return;
    }
    let builder = WebviewWindowBuilder::new(
        app,
        OVERLAY_LABEL,
        WebviewUrl::App("index.html?window=overlay".into()),
    )
    .title("Dictation Overlay")
    .inner_size(420.0, 112.0)
    .decorations(false)
    .transparent(true)
    .always_on_top(true)
    .skip_taskbar(true)
    .resizable(false)
    .focusable(false)
    .visible(false);

    match builder.build() {
        Ok(win) => {
            let _ = win.set_ignore_cursor_events(true);
            apply_no_activate_styles(&win);
            position_bottom_center(&win);
        }
        Err(e) => log::warn!("failed to create overlay window: {e}"),
    }
}

#[cfg(not(target_os = "windows"))]
pub fn init(_app: &AppHandle) {}

pub fn handle_event(app: &AppHandle, event: &Value) {
    if let Err(e) = app.emit_to(OVERLAY_LABEL, OVERLAY_EVENT_CHANNEL, event) {
        log::debug!("emitting overlay event: {e}");
    }
    #[cfg(target_os = "windows")]
    if let Some(show) = should_show_for_event(event) {
        let is_flash = event.get("type").and_then(Value::as_str) == Some("overlay.error");
        if let Some(st) = app.try_state::<OverlayState>() {
            if is_flash {
                let until = Instant::now() + FLASH_DURATION;
                *st.flash_until.lock().unwrap() = Some(until);
                let handle = app.clone();
                tauri::async_runtime::spawn(async move {
                    tokio::time::sleep(FLASH_DURATION).await;
                    if let Some(ost) = handle.try_state::<OverlayState>() {
                        let active = *ost.active.lock().unwrap();
                        let still_expired = ost
                            .flash_until
                            .lock()
                            .unwrap()
                            .map(|t| Instant::now() >= t)
                            .unwrap_or(true);
                        if !active && still_expired {
                            if let Some(win) = handle.get_webview_window(OVERLAY_LABEL) {
                                let _ = win.hide();
                            }
                        }
                    }
                });
            } else {
                *st.active.lock().unwrap() = show;
                if !show {
                    let flash_active = st
                        .flash_until
                        .lock()
                        .unwrap()
                        .map(|t| Instant::now() < t)
                        .unwrap_or(false);
                    if flash_active {
                        return;
                    }
                }
            }
        }
        if let Some(win) = app.get_webview_window(OVERLAY_LABEL) {
            if show {
                position_bottom_center(&win);
                show_no_activate(&win);
            } else {
                let _ = win.hide();
            }
        }
    }
}

#[cfg(target_os = "windows")]
fn apply_no_activate_styles(win: &tauri::WebviewWindow) {
    use windows_sys::Win32::UI::WindowsAndMessaging::{
        GetWindowLongPtrW, SetWindowLongPtrW, GWL_EXSTYLE, WS_EX_NOACTIVATE, WS_EX_TOOLWINDOW,
        WS_EX_TRANSPARENT,
    };
    if let Ok(hwnd) = win.hwnd() {
        unsafe {
            let ex = GetWindowLongPtrW(hwnd.0 as _, GWL_EXSTYLE);
            let next = ex
                | (WS_EX_NOACTIVATE as isize)
                | (WS_EX_TOOLWINDOW as isize)
                | (WS_EX_TRANSPARENT as isize);
            SetWindowLongPtrW(hwnd.0 as _, GWL_EXSTYLE, next);
        }
    }
}

#[cfg(target_os = "windows")]
fn show_no_activate(win: &tauri::WebviewWindow) {
    use windows_sys::Win32::UI::WindowsAndMessaging::{ShowWindow, SW_SHOWNOACTIVATE};
    if let Ok(hwnd) = win.hwnd() {
        unsafe {
            ShowWindow(hwnd.0 as _, SW_SHOWNOACTIVATE);
        }
    }
}

#[cfg(target_os = "windows")]
fn position_bottom_center(win: &tauri::WebviewWindow) {
    if let Ok(Some(monitor)) = win.primary_monitor() {
        let size = monitor.size();
        let pos = monitor.position();
        let scale = monitor.scale_factor();
        let w = (420.0 * scale) as i32;
        let h = (112.0 * scale) as i32;
        let margin = (48.0 * scale) as i32;
        let x = pos.x + (size.width as i32 - w) / 2;
        let y = pos.y + size.height as i32 - h - margin;
        let _ = win.set_position(tauri::PhysicalPosition::new(x, y));
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    #[test]
    fn overlay_visibility_tracks_active_states_and_errors() {
        assert_eq!(
            should_show_for_event(&json!({"type": "overlay.state", "state": "listening"})),
            Some(true)
        );
        assert_eq!(
            should_show_for_event(&json!({"type": "overlay.state", "state": "finishing"})),
            Some(true)
        );
        assert_eq!(
            should_show_for_event(&json!({"type": "overlay.state", "state": "idle"})),
            Some(false)
        );
        assert_eq!(
            should_show_for_event(&json!({"type": "overlay.error", "code": "info", "message": "Copied"})),
            Some(true)
        );
        assert_eq!(
            should_show_for_event(&json!({"type": "overlay.level", "rms": 0.3})),
            None
        );
    }
}
