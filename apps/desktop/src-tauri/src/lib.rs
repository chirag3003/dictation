mod bridge;
mod rpc;

use tauri::Manager;
use tauri_plugin_log::{Target, TargetKind};

use bridge::Bridge;

/// The one allow-listed command in front of the Go sidecar (ADR 0008).
/// Unknown methods are refused in Rust, before anything reaches the
/// sidecar; results and errors come back as they always do over Tauri.
#[tauri::command]
async fn hub_call(
    method: String,
    params: Option<serde_json::Value>,
    state: tauri::State<'_, Bridge>,
) -> Result<serde_json::Value, bridge::CallError> {
    if !bridge::is_allowed(&method) {
        return Err(bridge::CallError::invalid_request(format!(
            "the Hub cannot call {method}"
        )));
    }
    state.call(&method, params).await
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
        // The close-requested hook lives in the frontend (src/app/window.ts), which
        // flushes pending work and then destroys the window.
        // A second launch brings the open window forward instead of opening another.
        .plugin(tauri_plugin_single_instance::init(|app, _args, _cwd| {
            if let Some(window) = app.get_webview_window("main") {
                let _ = window.unminimize();
                let _ = window.show();
                let _ = window.set_focus();
            }
        }))
        .invoke_handler(tauri::generate_handler![hub_call])
        .setup(|app| {
            app.manage(Bridge::new(app.handle().clone()));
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
