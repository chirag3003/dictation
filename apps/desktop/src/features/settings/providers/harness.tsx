import { useState, type ReactNode } from "react";
import { render } from "@testing-library/react";
import { QueryClientProvider } from "@tanstack/react-query";
import { createMockAdapter, type ScenarioName } from "../../../hub/adapters/mock";
import { createQueryClient } from "../../../app/App";
import { HubProvider } from "../../../hub/react";
import { DialogProvider } from "../../../components/ui/Dialog";
import { ToastHost, ToastProvider } from "../../../components/ui/Toast";

function Providers({ mock, children }: { mock: ReturnType<typeof createMockAdapter>; children: ReactNode }) {
  const [client] = useState(createQueryClient);
  return (
    <QueryClientProvider client={client}>
      <HubProvider api={mock.api} mock={mock.controller}>
        <ToastProvider>
          <DialogProvider>
            {children}
            <ToastHost />
          </DialogProvider>
        </ToastProvider>
      </HubProvider>
    </QueryClientProvider>
  );
}

/** Render a Providers/stage component alone on the mock, in a scenario. */
export function renderOnMock(ui: ReactNode, scenario: ScenarioName = "ready") {
  const mock = createMockAdapter(scenario);
  const view = render(<Providers mock={mock}>{ui}</Providers>);
  return { ...view, ...mock };
}
