/**
 * Dialog: an in-app confirmation that resolves to true on confirm.
 *
 *   const confirm = useConfirm();
 *   if (await confirm({ title: "Delete?", body: "…", okLabel: "Delete", danger: true })) …
 *
 * Render `<DialogProvider>` once near the root; it renders the <dialog>.
 */
import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import styles from "./Dialog.module.css";

export interface ConfirmOptions {
  title: string;
  body: string;
  okLabel?: string;
  danger?: boolean;
}

type Confirm = (options: ConfirmOptions) => Promise<boolean>;
const DialogContext = createContext<Confirm | null>(null);

interface Open extends ConfirmOptions {
  resolve(ok: boolean): void;
}

export function DialogProvider({ children }: { children: ReactNode }) {
  const [open, setOpen] = useState<Open | null>(null);
  const ref = useRef<HTMLDialogElement>(null);

  const confirm = useCallback<Confirm>(
    (options) =>
      new Promise<boolean>((resolve) => {
        // A new request settles any dialog still open as cancelled.
        setOpen((prev) => {
          prev?.resolve(false);
          return { ...options, resolve };
        });
      }),
    [],
  );

  useEffect(() => {
    const d = ref.current;
    if (open && d && !d.open) d.showModal();
  }, [open]);

  const done = (ok: boolean) => {
    open?.resolve(ok);
    ref.current?.close();
    setOpen(null);
  };

  return (
    <DialogContext.Provider value={confirm}>
      {children}
      <dialog ref={ref} className={styles.dialog} onCancel={() => done(false)} aria-labelledby="dialog-title">
        {open && (
          <>
            <h3 id="dialog-title">{open.title}</h3>
            <p>{open.body}</p>
            <div className={styles.acts}>
              <button type="button" className={styles.btn} onClick={() => done(false)}>
                Cancel
              </button>
              <button
                type="button"
                className={`${styles.btn} ${styles.primary} ${open.danger ? styles.danger : ""}`}
                onClick={() => done(true)}
              >
                {open.okLabel ?? "Continue"}
              </button>
            </div>
          </>
        )}
      </dialog>
    </DialogContext.Provider>
  );
}

export function useConfirm(): Confirm {
  const v = useContext(DialogContext);
  if (!v) throw new Error("useConfirm outside DialogProvider");
  return v;
}
