/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** `mock` selects the mock adapter in development; production always uses `tauri`. */
  readonly VITE_HUB_ADAPTER?: "mock" | "tauri";
}
