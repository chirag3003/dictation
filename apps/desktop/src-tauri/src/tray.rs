//! Windows system tray icon and menu (ADR 0010).

use serde_json::{json, Value};
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::Mutex;
use tauri::menu::{Menu, MenuItem, PredefinedMenuItem};
use tauri::tray::{MouseButton, MouseButtonState, TrayIconBuilder, TrayIconEvent};
use tauri::{AppHandle, Manager, Wry};

use crate::bridge::Bridge;

pub struct TrayState {
    paused: AtomicBool,
    status_item: Mutex<Option<MenuItem<Wry>>>,
    pause_item: Mutex<Option<MenuItem<Wry>>>,
}

impl TrayState {
    pub fn new() -> Self {
        Self {
            paused: AtomicBool::new(false),
            status_item: Mutex::new(None),
            pause_item: Mutex::new(None),
        }
    }
}

/// Maps a Dictation state string to the human-readable tray status label.
pub fn status_label(state: &str) -> &'static str {
    match state {
        "listening" => "Listening",
        "finishing" | "inserting" => "Finishing…",
        "paused" => "Paused",
        "down" | "service-down" => "Service not running",
        _ => "Ready",
    }
}

#[cfg(target_os = "windows")]
pub fn init(app: &AppHandle) -> tauri::Result<()> {
    let status = MenuItem::with_id(app, "status", "Ready", false, None::<&str>)?;
    let sep = PredefinedMenuItem::separator(app)?;
    let pause = MenuItem::with_id(app, "pause", "Pause Dictation", true, None::<&str>)?;
    let open = MenuItem::with_id(app, "open", "Open Hub", true, None::<&str>)?;
    let quit = MenuItem::with_id(app, "quit", "Quit", true, None::<&str>)?;

    let menu = Menu::with_items(app, &[&status, &sep, &pause, &open, &quit])?;

    if let Some(state) = app.try_state::<TrayState>() {
        *state.status_item.lock().unwrap() = Some(status);
        *state.pause_item.lock().unwrap() = Some(pause);
    }

    let mut builder = TrayIconBuilder::with_id("dictation-tray")
        .menu(&menu)
        .tooltip("Dictation — Ready")
        .on_menu_event(|app, event| match event.id.as_ref() {
            "open" => show_hub(app),
            "pause" => toggle_pause(app),
            "quit" => quit_all(app),
            _ => {}
        })
        .on_tray_icon_event(|tray, event| {
            if let TrayIconEvent::Click {
                button: MouseButton::Left,
                button_state: MouseButtonState::Up,
                ..
            } = event
            {
                show_hub(tray.app_handle());
            }
        });

    if let Some(icon) = app.default_window_icon().cloned() {
        builder = builder.icon(icon);
    }

    builder.build(app)?;
    Ok(())
}

#[cfg(not(target_os = "windows"))]
pub fn init(_app: &AppHandle) -> tauri::Result<()> {
    Ok(())
}

pub fn show_hub(app: &AppHandle) {
    if let Some(window) = app.get_webview_window("main") {
        let _ = window.unminimize();
        let _ = window.show();
        let _ = window.set_focus();
    }
}

fn toggle_pause(app: &AppHandle) {
    let next = app
        .try_state::<TrayState>()
        .map(|s| !s.paused.load(Ordering::SeqCst))
        .unwrap_or(true);
    let handle = app.clone();
    tauri::async_runtime::spawn(async move {
        let bridge = handle.state::<Bridge>();
        if bridge
            .call("service.setPaused", Some(json!({ "on": next })))
            .await
            .is_ok()
        {
            if let Some(state) = handle.try_state::<TrayState>() {
                state.paused.store(next, Ordering::SeqCst);
                if let Some(item) = state.pause_item.lock().unwrap().as_ref() {
                    let _ = item.set_text(if next { "Resume Dictation" } else { "Pause Dictation" });
                }
            }
        }
    });
}

fn quit_all(app: &AppHandle) {
    let handle = app.clone();
    tauri::async_runtime::spawn(async move {
        let bridge = handle.state::<Bridge>();
        let _ = bridge.call("service.shutdown", None).await;
        bridge.stop();
        handle.exit(0);
    });
}

pub fn handle_event(app: &AppHandle, event: &Value) {
    let Some(kind) = event.get("type").and_then(Value::as_str) else {
        return;
    };
    let Some(state) = app.try_state::<TrayState>() else {
        return;
    };
    if kind == "overlay.state" {
        let st = event.get("state").and_then(Value::as_str).unwrap_or("idle");
        let paused = st == "paused";
        state.paused.store(paused, Ordering::SeqCst);
        let label = status_label(st);
        if let Some(item) = state.status_item.lock().unwrap().as_ref() {
            let _ = item.set_text(label);
        }
        if let Some(item) = state.pause_item.lock().unwrap().as_ref() {
            let _ = item.set_text(if paused { "Resume Dictation" } else { "Pause Dictation" });
        }
        if let Some(tray) = app.tray_by_id("dictation-tray") {
            let _ = tray.set_tooltip(Some(format!("Dictation — {label}")));
        }
    } else if kind == "overlay.error" {
        let msg = event.get("message").and_then(Value::as_str).unwrap_or("Error");
        if let Some(tray) = app.tray_by_id("dictation-tray") {
            let _ = tray.set_tooltip(Some(format!("Dictation — {msg}")));
        }
    } else if kind == "engine.status" {
        let conn = event.get("connection").and_then(Value::as_str).unwrap_or("");
        if conn == "service-down" || conn == "bridge-unavailable" {
            let label = status_label("down");
            if let Some(item) = state.status_item.lock().unwrap().as_ref() {
                let _ = item.set_text(label);
            }
            if let Some(tray) = app.tray_by_id("dictation-tray") {
                let _ = tray.set_tooltip(Some(format!("Dictation — {label}")));
            }
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn status_labels_match_states() {
        assert_eq!(status_label("idle"), "Ready");
        assert_eq!(status_label("listening"), "Listening");
        assert_eq!(status_label("finishing"), "Finishing…");
        assert_eq!(status_label("paused"), "Paused");
        assert_eq!(status_label("down"), "Service not running");
    }
}
