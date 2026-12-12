//! Window chrome (ADR 0008): macOS gets the native traffic lights in an
//! overlay title bar, so the Hub reports `nativeWindowControls` and hides
//! its own buttons. Elsewhere the window stays frameless with the Hub's bar.
//! The Hub owns the window, so it (not the Go engine) reports this.

use serde_json::{Value, json};

/// Whether this build's window has native controls.
pub const NATIVE_WINDOW_CONTROLS: bool = cfg!(target_os = "macos");

/// Adds `nativeWindowControls` to a `platform.info` result. Anything that
/// isn't an object with a `capabilities` object is left alone.
pub fn with_window_capabilities(mut info: Value, native: bool) -> Value {
    if let Some(caps) = info.get_mut("capabilities").and_then(Value::as_object_mut) {
        caps.insert("nativeWindowControls".into(), json!(native));
    }
    info
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn reports_native_controls_in_platform_info() {
        let info = json!({"version": "1", "apiVersion": 1, "capabilities": {"insertAgain": true}});
        let out = with_window_capabilities(info, true);
        assert_eq!(out["capabilities"]["nativeWindowControls"], json!(true));
        assert_eq!(out["capabilities"]["insertAgain"], json!(true));
    }

    #[test]
    fn overrides_what_the_engine_said() {
        let info = json!({"capabilities": {"nativeWindowControls": true}});
        let out = with_window_capabilities(info, false);
        assert_eq!(out["capabilities"]["nativeWindowControls"], json!(false));
    }

    #[test]
    fn leaves_other_shapes_alone() {
        assert_eq!(with_window_capabilities(json!(null), true), json!(null));
        assert_eq!(with_window_capabilities(json!({"x": 1}), true), json!({"x": 1}));
    }
}
