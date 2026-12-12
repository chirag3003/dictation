/**
 * Toast: one short note at a time, optionally with an Undo action. Ported
 * from the current Hub (2.2 s plain, 5 s when there's something to undo).
 *
 *   const toast = useToast();
 *   toast.show("Saved");
 *   toast.show("Deleted", { undo: () => restore() });
 *
 * Render `<ToastHost />` once, inside the positioned content area.
 */
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import styles from "./Toast.module.css";

export const TOAST_MS = 2200;
export const UNDO_MS = 5000;

interface ToastState {
  message: string;
  undo?: () => void;
  key: number;
}

interface ToastApi {
  show(message: string, options?: { undo?: () => void }): void;
  hide(): void;
}

const ToastApiContext = createContext<ToastApi | null>(null);
const ToastStateContext = createContext<{ toast: ToastState | null; visible: boolean; hide(): void } | null>(null);

export function ToastProvider({ children }: { children: ReactNode }) {
  const [toast, setToast] = useState<ToastState | null>(null);
  const [visible, setVisible] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  const counter = useRef(0);

  const hide = useCallback(() => {
    clearTimeout(timer.current);
    setVisible(false);
  }, []);

  const show = useCallback<ToastApi["show"]>(
    (message, options) => {
      clearTimeout(timer.current);
      setToast({ message, undo: options?.undo, key: ++counter.current });
      setVisible(true);
      timer.current = setTimeout(hide, options?.undo ? UNDO_MS : TOAST_MS);
    },
    [hide],
  );

  useEffect(() => () => clearTimeout(timer.current), []);

  const api = useMemo(() => ({ show, hide }), [show, hide]);
  const state = useMemo(() => ({ toast, visible, hide }), [toast, visible, hide]);
  return (
    <ToastApiContext.Provider value={api}>
      <ToastStateContext.Provider value={state}>{children}</ToastStateContext.Provider>
    </ToastApiContext.Provider>
  );
}

export function useToast(): ToastApi {
  const v = useContext(ToastApiContext);
  if (!v) throw new Error("useToast outside ToastProvider");
  return v;
}

export function ToastHost() {
  const state = useContext(ToastStateContext);
  if (!state) throw new Error("ToastHost outside ToastProvider");
  const { toast, visible, hide } = state;
  return (
    <div className={`${styles.toast} ${visible ? styles.show : ""}`} role="status">
      {toast && (
        <>
          <span>{toast.message}</span>
          {toast.undo && (
            <button
              type="button"
              onClick={() => {
                hide();
                toast.undo?.();
              }}
            >
              Undo
            </button>
          )}
        </>
      )}
    </div>
  );
}
