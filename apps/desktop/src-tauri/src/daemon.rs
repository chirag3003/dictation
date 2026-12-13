//! Detached launch of `dictationd.exe` on Windows (ADR 0003, ADR 0010).
//! Launching `dictationd` detached guarantees that closing, restarting, or
//! crashing the Tauri shell never unloads loaded Speech or Cleanup models.

#[cfg(target_os = "windows")]
pub fn ensure_daemon_running() {
    use std::os::windows::process::CommandExt;
    use std::path::PathBuf;
    use std::process::{Command, Stdio};

    const CREATE_NO_WINDOW: u32 = 0x0800_0000;
    const DETACHED_PROCESS: u32 = 0x0000_0008;

    let Ok(exe) = std::env::current_exe() else {
        return;
    };
    let Some(dir) = exe.parent() else {
        return;
    };
    let candidates = [
        dir.join("dictationd.exe"),
        dir.join("binaries").join("dictationd.exe"),
    ];
    let Some(bin): Option<PathBuf> = candidates.into_iter().find(|p| p.is_file()) else {
        log::info!("dictationd.exe not found next to desktop binary; skipping auto-launch");
        return;
    };

    // Prepend bundled resources dir to PATH so Windows' DLL loader finds
    // sherpa-onnx runtime DLLs next to dictationd.exe.
    let mut cmd = Command::new(&bin);
    let resources_dir = dir.join("resources");
    if resources_dir.is_dir() {
        let existing = std::env::var_os("PATH").unwrap_or_default();
        let mut new_path = resources_dir.into_os_string();
        new_path.push(";");
        new_path.push(existing);
        cmd.env("PATH", new_path);
    }

    // dictationd itself enforces single-instance via its AF_UNIX socket, so
    // spawning it when already running is a safe no-op that exits immediately.
    match cmd
        .stdin(Stdio::null())
        .stdout(Stdio::null())
        .stderr(Stdio::null())
        .creation_flags(CREATE_NO_WINDOW | DETACHED_PROCESS)
        .spawn()
    {
        Ok(child) => log::info!("ensured dictationd running (pid {})", child.id()),
        Err(e) => log::warn!("failed to launch {}: {e}", bin.display()),
    }
}

#[cfg(not(target_os = "windows"))]
pub fn ensure_daemon_running() {}
