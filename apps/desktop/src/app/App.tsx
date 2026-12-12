import { useState, type ReactNode } from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { HubRuntime } from "../hub/select";
import { HubProvider } from "../hub/react";
import { DialogProvider } from "../components/ui/Dialog";
import { ToastProvider } from "../components/ui/Toast";
import { UndoProvider } from "../components/ui/Undo";
import { Shell } from "../shell/Shell";
import { Launch } from "./Launch";
import { ThemeProvider } from "./theme";

export const createQueryClient = () =>
  new QueryClient({ defaultOptions: { queries: { retry: false, refetchOnWindowFocus: false } } });

/**
 * The whole Hub on top of a runtime (adapter). Tests render this with a mock
 * runtime; `main.tsx` renders it with the one chosen at build time.
 * `devTools` is rendered inside every provider (the mock's scenario panel).
 * To restart the app (new cache, launch routing again) remount it with a key.
 */
export function App({ runtime, devTools }: { runtime: HubRuntime; devTools?: ReactNode }) {
  const [client] = useState(createQueryClient);
  return (
    <QueryClientProvider client={client}>
      <HubProvider api={runtime.api} mock={runtime.mock}>
        <ThemeProvider>
          <ToastProvider>
            <DialogProvider>
              <Launch>
                <UndoProvider>
                  <Shell />
                </UndoProvider>
              </Launch>
              {devTools}
            </DialogProvider>
          </ToastProvider>
        </ThemeProvider>
      </HubProvider>
    </QueryClientProvider>
  );
}
