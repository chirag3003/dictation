/**
 * Settings › Models, through the Hub API seam (the whole app on the mock
 * adapter): both lists, download with live progress, a failed download,
 * delete with confirmation, use, and leaving the page.
 */
import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { HubTransport } from "../../../hub/api";
import { DOWNLOAD_TICK_MS } from "../../../hub/adapters/mock/models";
import type { ScenarioName } from "../../../hub/adapters/mock";
import { render } from "@testing-library/react";
import { QueryClientProvider } from "@tanstack/react-query";
import { createQueryClient } from "../../../app/App";
import { createMockAdapter } from "../../../hub/adapters/mock";
import { HubProvider } from "../../../hub/react";
import { DialogProvider } from "../../../components/ui/Dialog";
import { ToastHost, ToastProvider } from "../../../components/ui/Toast";
import { ModelsPage } from "./ModelsPage";

function record(transport: HubTransport) {
  const calls: Array<[string, unknown]> = [];
  const call = transport.call.bind(transport);
  vi.spyOn(transport, "call").mockImplementation(async (method, params) => {
    calls.push([method, params]);
    return call(method, params);
  });
  return calls;
}

/** The page on the mock, inside the providers the app gives every screen. */
function openModels(scenario: ScenarioName = "ready") {
  const mock = createMockAdapter(scenario);
  const view = render(
    <QueryClientProvider client={createQueryClient()}>
      <HubProvider api={mock.api} mock={mock.controller}>
        <ToastProvider>
          <DialogProvider>
            <ModelsPage />
            <ToastHost />
          </DialogProvider>
        </ToastProvider>
      </HubProvider>
    </QueryClientProvider>,
  );
  return { ...view, ...mock };
}

/** The table row of the model with that name. */
const rowOf = (name: RegExp) => within(screen.getByRole("rowheader", { name }).closest("tr")!);

afterEach(() => vi.useRealTimers());

describe("Models page", () => {
  it("lists both kinds of model with size, memory, speed and state", async () => {
    openModels();
    expect(await screen.findByRole("heading", { name: "Speech model" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Smart cleanup model" })).toBeInTheDocument();

    const nemotron = rowOf(/Nemotron/);
    expect(nemotron.getByText("int8, 560 ms")).toBeInTheDocument();
    expect(nemotron.getByText("464 MB")).toBeInTheDocument();
    expect(nemotron.getByText("In use")).toBeInTheDocument();
    expect(nemotron.queryByRole("button", { name: "Delete" })).toBeNull();
    expect(rowOf(/^Parakeet TDT 0.6B$/).getByRole("button", { name: "Use" })).toBeInTheDocument();
    expect(rowOf(/ultra/).getByRole("button", { name: "Download" })).toBeInTheDocument();

    const big = rowOf(/Qwen3.5 9B/);
    expect(big.getByText("~5.7 GB")).toBeInTheDocument();
    expect(big.getByText("Slow")).toBeInTheDocument();
    expect(big.getByText("Over 3 GB budget")).toBeInTheDocument();
    expect(rowOf(/Qwen3.5 0.8B/).getByText("Fastest")).toBeInTheDocument();
    expect(rowOf(/Qwen3.5 2B/).getByText("In use")).toBeInTheDocument();
  });

  it("shows a download from models.progress events and installs the model when it ends", async () => {
    const user = userEvent.setup();
    const { transport } = openModels();
    const calls = record(transport);
    await screen.findByRole("heading", { name: "Speech model" });
    vi.useFakeTimers({ shouldAdvanceTime: true });

    await user.click(rowOf(/ultra/).getByRole("button", { name: "Download" }));
    expect(calls).toContainEqual(["models.download", { id: "parakeet-tdt-0.6b-ultra-int8" }]);
    await waitFor(() => expect(rowOf(/ultra/).getByRole("progressbar")).toBeInTheDocument());

    await act(() => vi.advanceTimersByTimeAsync(DOWNLOAD_TICK_MS));
    await waitFor(() => expect(rowOf(/ultra/).getByText("122 MB / 487 MB")).toBeInTheDocument());
    await act(() => vi.advanceTimersByTimeAsync(DOWNLOAD_TICK_MS));
    await waitFor(() => expect(rowOf(/ultra/).getByText("244 MB / 487 MB")).toBeInTheDocument());

    await act(() => vi.advanceTimersByTimeAsync(DOWNLOAD_TICK_MS * 2));
    await waitFor(() => expect(rowOf(/ultra/).getByRole("button", { name: "Use" })).toBeInTheDocument());
    expect(rowOf(/ultra/).queryByRole("progressbar")).toBeNull();
  });

  it("shows a failed download as the current Hub does, and retries", async () => {
    const user = userEvent.setup();
    openModels("models-download-fails");
    await screen.findByRole("heading", { name: "Speech model" });
    vi.useFakeTimers({ shouldAdvanceTime: true });

    await user.click(rowOf(/ultra/).getByRole("button", { name: "Download" }));
    await act(() => vi.advanceTimersByTimeAsync(DOWNLOAD_TICK_MS * 2));
    await waitFor(() => expect(rowOf(/ultra/).getByText("Download failed")).toBeInTheDocument());
    expect(rowOf(/ultra/).getByText("Download failed")).toHaveAttribute(
      "title",
      "download failed: connection reset by peer",
    );
    expect(rowOf(/ultra/).getByRole("button", { name: "Retry" })).toBeInTheDocument();

    await user.click(rowOf(/ultra/).getByRole("button", { name: "Retry" }));
    await waitFor(() => expect(rowOf(/ultra/).getByRole("progressbar")).toBeInTheDocument());
  });

  it("deletes after a confirmation, and not when it is cancelled", async () => {
    const user = userEvent.setup();
    const { transport } = openModels();
    const calls = record(transport);
    await screen.findByRole("heading", { name: "Speech model" });

    await user.click(rowOf(/^Parakeet TDT 0.6B$/).getByRole("button", { name: "Delete" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("Delete Parakeet TDT 0.6B?")).toBeInTheDocument();
    expect(
      within(dialog).getByText("It is removed from this computer. You can download it again later."),
    ).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(calls.filter(([m]) => m === "models.delete")).toEqual([]);

    await user.click(rowOf(/^Parakeet TDT 0.6B$/).getByRole("button", { name: "Delete" }));
    await user.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Delete" }));
    expect(await screen.findByText("Deleted")).toBeInTheDocument();
    expect(calls).toContainEqual(["models.delete", { id: "parakeet-tdt-0-6b" }]);
    await waitFor(() =>
      expect(rowOf(/^Parakeet TDT 0.6B$/).getByRole("button", { name: "Download" })).toBeInTheDocument(),
    );
  });

  it("switches the model in use", async () => {
    const user = userEvent.setup();
    const { transport } = openModels();
    const calls = record(transport);
    await screen.findByRole("heading", { name: "Speech model" });

    await user.click(rowOf(/^Parakeet TDT 0.6B$/).getByRole("button", { name: "Use" }));
    expect(await screen.findByText("Now using Parakeet TDT 0.6B")).toBeInTheDocument();
    expect(calls).toContainEqual(["models.use", { id: "parakeet-tdt-0-6b" }]);
    await waitFor(() => expect(rowOf(/^Parakeet TDT 0.6B$/).getByText("In use")).toBeInTheDocument());
    expect(rowOf(/Nemotron/).getByRole("button", { name: "Use" })).toBeInTheDocument();
  });

  it("downloads, uses and deletes Cleanup models through their own methods", async () => {
    const user = userEvent.setup();
    const { transport } = openModels();
    const calls = record(transport);
    await screen.findByRole("heading", { name: "Speech model" });
    vi.useFakeTimers({ shouldAdvanceTime: true });

    await user.click(rowOf(/Qwen3.5 4B/).getByRole("button", { name: "Download" }));
    expect(calls).toContainEqual(["models.cleanupDownload", { id: "qwen3.5-4b-q4_k_m" }]);
    await act(() => vi.advanceTimersByTimeAsync(DOWNLOAD_TICK_MS * 4));
    await waitFor(() => expect(rowOf(/Qwen3.5 4B/).getByRole("button", { name: "Use" })).toBeInTheDocument());

    await user.click(rowOf(/Qwen3.5 4B/).getByRole("button", { name: "Use" }));
    expect(calls).toContainEqual(["models.cleanupUse", { id: "qwen3.5-4b-q4_k_m" }]);
    await waitFor(() => expect(rowOf(/Qwen3.5 4B/).getByText("In use")).toBeInTheDocument());

    await user.click(rowOf(/Qwen3.5 2B/).getByRole("button", { name: "Delete" }));
    await user.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Delete" }));
    expect(calls).toContainEqual(["models.cleanupDelete", { id: "qwen3.5-2b-q4_k_m" }]);
  });

  it("starts with a download already under way", async () => {
    openModels("models-downloading");
    expect(await screen.findByText("54 MB / 134 MB")).toBeInTheDocument();
    expect(screen.getByText("1.10 GB / 2.74 GB")).toBeInTheDocument();
  });

  it("stops listening when the page is left, without cancelling the download", async () => {
    const user = userEvent.setup();
    const view = openModels();
    const { transport, controller } = view;
    const calls = record(transport);
    await screen.findByRole("heading", { name: "Speech model" });
    vi.useFakeTimers({ shouldAdvanceTime: true });
    await user.click(rowOf(/ultra/).getByRole("button", { name: "Download" }));
    await waitFor(() => expect(rowOf(/ultra/).getByRole("progressbar")).toBeInTheDocument());

    const listening = vi.spyOn(console, "error");
    view.unmount();
    await act(() => vi.advanceTimersByTimeAsync(DOWNLOAD_TICK_MS * 2));
    // The download kept going: nothing asked the engine to stop it, and the
    // events that arrived with the page closed touched no unmounted state.
    expect(calls.filter(([m]) => /delete|cancel/i.test(m))).toEqual([]);
    expect(listening).not.toHaveBeenCalled();

    controller.emit({ type: "models.progress", id: "moonshine-v2-base-en", done: 1, total: 2 });
    expect(listening).not.toHaveBeenCalled();
  });

  it("explains a refusal from the engine", async () => {
    const user = userEvent.setup();
    const { transport } = openModels();
    await screen.findByRole("heading", { name: "Speech model" });
    vi.spyOn(transport, "call").mockRejectedValueOnce(new Error("this is the model in use; select another one first"));
    await user.click(rowOf(/^Parakeet TDT 0.6B$/).getByRole("button", { name: "Use" }));
    expect(await screen.findByText("this is the model in use; select another one first")).toBeInTheDocument();
  });
});
