/**
 * Providers, stage switch and Writing cleanup tests, through the Hub API
 * seam: components on the mock adapter, calls recorded at the transport.
 */
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { HubTransport } from "../../../hub/api";
import { renderOnMock } from "./harness";
import { ProvidersPanel, StageSwitch, WritingPanel } from "./index";

function record(transport: HubTransport) {
  const calls: Array<[string, unknown]> = [];
  const call = transport.call.bind(transport);
  vi.spyOn(transport, "call").mockImplementation(async (method, params) => {
    calls.push([method, params]);
    return call(method, params);
  });
  return (method: string) => calls.filter(([m]) => m === method).map(([, p]) => p);
}

const toast = () => screen.getByRole("status");

describe("Providers", () => {
  it("lists the Providers with their preset, and explains the empty state", async () => {
    renderOnMock(<ProvidersPanel />, "ready");
    expect(await screen.findByRole("button", { name: "Remove OpenAI" })).toBeInTheDocument();
    expect(screen.queryByText("No Providers yet")).not.toBeInTheDocument();
  });

  it("says so when there are no Providers", async () => {
    renderOnMock(<ProvidersPanel />, "providers-none");
    expect(await screen.findByText("No Providers yet")).toBeInTheDocument();
    expect(screen.getByText("Dictation runs fully offline. Add a Provider below to use cloud models.")).toBeInTheDocument();
  });

  it("suggests a numbered name when the preset's is taken", async () => {
    renderOnMock(<ProvidersPanel />, "ready");
    expect(await screen.findByRole("textbox", { name: "Provider name" })).toHaveValue("OpenAI 2");
  });

  describe("form validation", () => {
    it("asks for a name, a base URL for Custom, an http(s) URL and a key", async () => {
      const user = userEvent.setup();
      const { transport } = renderOnMock(<ProvidersPanel />, "providers-none");
      const calls = record(transport);
      await screen.findByText("No Providers yet");
      const add = screen.getByRole("button", { name: "Add" });

      await user.clear(screen.getByRole("textbox", { name: "Provider name" }));
      await user.click(add);
      expect(toast()).toHaveTextContent("Give the Provider a name.");

      await user.type(screen.getByRole("textbox", { name: "Provider name" }), "Mine");
      await user.click(add);
      expect(toast()).toHaveTextContent("Paste the Provider's key.");

      await user.selectOptions(screen.getByRole("combobox", { name: "Provider preset" }), "custom");
      expect(screen.getByRole("textbox", { name: "Provider name" })).toHaveValue(""); // Custom has no suggestion
      await user.type(screen.getByRole("textbox", { name: "Provider name" }), "Ollama");
      await user.type(screen.getByLabelText("Key"), "k");
      await user.click(add);
      expect(toast()).toHaveTextContent("Enter the base URL, such as http://localhost:11434/v1.");

      await user.type(screen.getByRole("textbox", { name: "Base URL" }), "localhost:11434");
      await user.click(add);
      expect(toast()).toHaveTextContent("The base URL must start with http:// or https://.");
      expect(calls("providers.add")).toHaveLength(0);
    });
  });

  it("adds a Provider from a preset and clears the key from the form", async () => {
    const user = userEvent.setup();
    const { transport, api } = renderOnMock(<ProvidersPanel />, "providers-none");
    const calls = record(transport);
    await screen.findByText("No Providers yet");
    expect(screen.getByText(/Recommended models: gpt-live-transcribe for speech, gpt-4.1-nano for cleanup\./)).toBeInTheDocument();

    await user.type(screen.getByLabelText("Key"), "sk-secret");
    await user.click(screen.getByRole("button", { name: "Add" }));

    await screen.findByRole("button", { name: "Remove OpenAI" });
    expect(toast()).toHaveTextContent("Added OpenAI");
    expect(calls("providers.add")).toEqual([{ preset: "openai", name: "OpenAI", baseUrl: "", key: "sk-secret" }]);
    expect(screen.getByLabelText("Key")).toHaveValue("");
    // Keys are sent once and never read back: no response carries one.
    expect(JSON.stringify(await api.providers.page())).not.toContain("sk-secret");
  });

  it("adds a Custom Provider with a base URL", async () => {
    const user = userEvent.setup();
    const { transport } = renderOnMock(<ProvidersPanel />, "providers-none");
    const calls = record(transport);
    await screen.findByText("No Providers yet");
    await user.selectOptions(screen.getByRole("combobox", { name: "Provider preset" }), "custom");
    expect(screen.getByText(/Any service that speaks the OpenAI API/)).toBeInTheDocument();
    await user.type(screen.getByRole("textbox", { name: "Provider name" }), "Ollama");
    await user.type(screen.getByRole("textbox", { name: "Base URL" }), "http://localhost:11434/v1");
    await user.type(screen.getByLabelText("Key"), "k");
    await user.click(screen.getByRole("button", { name: "Add" }));

    await screen.findByText("Custom · http://localhost:11434/v1");
    expect(calls("providers.add")).toEqual([
      { preset: "custom", name: "Ollama", baseUrl: "http://localhost:11434/v1", key: "k" },
    ]);
  });

  it("tests a Provider and reports the check", async () => {
    const user = userEvent.setup();
    renderOnMock(<ProvidersPanel />, "ready");
    await user.click(await screen.findByRole("button", { name: "Test" }));
    expect(await screen.findByText("The key works")).toBeInTheDocument();
  });

  it("replaces a key, and a key that fails its check is saved with a warning", async () => {
    const user = userEvent.setup();
    const { transport } = renderOnMock(<ProvidersPanel />, "ready");
    const calls = record(transport);
    await user.click(await screen.findByRole("button", { name: "Replace key" }));
    await user.type(screen.getByLabelText("New key for OpenAI"), "bad-key");
    await user.click(screen.getByRole("button", { name: "Save key" }));
    expect(await screen.findByText("Key saved, but the check failed: 401 Unauthorized")).toBeInTheDocument();
    expect(calls("providers.replaceKey")).toEqual([{ id: "openai-1", key: "bad-key" }]);
    expect(screen.queryByLabelText("New key for OpenAI")).not.toBeInTheDocument();

    await user.click(await screen.findByRole("button", { name: "Test" }));
    expect(await screen.findByText("401 Unauthorized")).toBeInTheDocument();
  });

  it("removes a Provider after confirming", async () => {
    const user = userEvent.setup();
    const { transport } = renderOnMock(<ProvidersPanel />, "ready");
    const calls = record(transport);
    await user.click(await screen.findByRole("button", { name: "Remove OpenAI" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("Remove OpenAI?")).toBeInTheDocument();
    expect(within(dialog).getByText("Its key is deleted from your keyring.")).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Remove" }));
    expect(await screen.findByText("No Providers yet")).toBeInTheDocument();
    expect(calls("providers.remove")).toEqual([{ id: "openai-1" }]);
  });

  it("refuses to remove a Provider a stage uses, with the current message", async () => {
    const user = userEvent.setup();
    renderOnMock(<ProvidersPanel />, "stage-cloud");
    await user.click(await screen.findByRole("button", { name: "Remove OpenAI" }));
    await user.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Remove" }));
    await waitFor(() =>
      expect(toast()).toHaveTextContent("the Provider is in use: the Cleanup model uses it; switch that first"),
    );
    expect(screen.getByRole("button", { name: "Remove OpenAI" })).toBeInTheDocument();
  });

  it("explains when the engine can't be reached", async () => {
    renderOnMock(<ProvidersPanel />, "service-down");
    expect(await screen.findByText("Couldn't load your Providers")).toBeInTheDocument();
  });
});

describe("Stage switch", () => {
  it("can't go Cloud without a Provider", async () => {
    const user = userEvent.setup();
    renderOnMock(<StageSwitch stage="speech" />, "providers-none");
    await user.click(await screen.findByRole("button", { name: "In the Cloud" }));
    expect(screen.getByText("Add a Provider with your key on Settings → Providers first.")).toBeInTheDocument();
  });

  it("can't go Cloud without a model", async () => {
    const user = userEvent.setup();
    const { transport } = renderOnMock(<StageSwitch stage="cleanup" />, "ready");
    const calls = record(transport);
    await user.click(await screen.findByRole("button", { name: "In the Cloud" }));
    const model = screen.getByRole("combobox", { name: "Cleanup model" });
    expect(model).toHaveValue("gpt-4.1-nano"); // the preset's recommendation
    await user.clear(model);
    await user.click(screen.getByRole("button", { name: "Use the Cloud" }));
    expect(toast()).toHaveTextContent("Choose or type a model first.");
    expect(calls("providers.setStage")).toHaveLength(0);
  });

  it("asks for consent once per Provider and stage, saying what is sent", async () => {
    const user = userEvent.setup();
    const { transport } = renderOnMock(<StageSwitch stage="cleanup" />, "ready");
    const calls = record(transport);
    await user.click(await screen.findByRole("button", { name: "In the Cloud" }));
    await user.click(screen.getByRole("button", { name: "Use the Cloud" }));

    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("Send to OpenAI?")).toBeInTheDocument();
    expect(
      within(dialog).getByText(
        "The Transcript text of every Dictation, and the Style's instructions, are sent to the Provider to clean up. Dictation stops being fully offline for the cleanup model. You can switch back to Local at any time.",
      ),
    ).toBeInTheDocument();

    // Declining changes nothing.
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(calls("providers.giveConsent")).toHaveLength(0);
    expect(calls("providers.setStage")).toHaveLength(0);

    await user.click(screen.getByRole("button", { name: "Use the Cloud" }));
    await user.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Send to OpenAI" }));
    await screen.findByText("Cloud ready");
    expect(calls("providers.giveConsent")).toEqual([{ stage: "cleanup", provider: "openai-1" }]);
    expect(calls("providers.setStage")).toEqual([
      { stage: "cleanup", mode: "cloud", provider: "openai-1", model: "gpt-4.1-nano" },
    ]);
    expect(toast()).toHaveTextContent("Cleanup now runs in the Cloud. Applies from your next dictation");

    // Back to Local, then Cloud again: no second dialog.
    await user.click(screen.getByRole("button", { name: "On this computer" }));
    await waitFor(() => expect(toast()).toHaveTextContent("Cleanup runs on this computer."));
    await user.click(screen.getByRole("button", { name: "In the Cloud" }));
    await user.click(screen.getByRole("button", { name: "Use the Cloud" }));
    await waitFor(() => expect(calls("providers.setStage")).toHaveLength(3));
    expect(calls("providers.giveConsent")).toHaveLength(1);
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("starts from the saved Cloud stage and shows its status", async () => {
    renderOnMock(<StageSwitch stage="cleanup" />, "stage-cloud");
    expect(await screen.findByText("Cloud ready")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "In the Cloud" })).toHaveAttribute("aria-pressed", "true");
    expect(screen.getByRole("combobox", { name: "Cleanup model" })).toHaveValue("gpt-4.1-nano");
    expect(screen.getByRole("button", { name: "Save" })).toBeInTheDocument();
  });

  it("offers the Provider's models to pick from", async () => {
    renderOnMock(<StageSwitch stage="cleanup" />, "stage-cloud");
    expect(await screen.findByText("Pick from 3 models, or type a name.")).toBeInTheDocument();
  });

  it("falls back to typing a model name when the list can't be fetched", async () => {
    const user = userEvent.setup();
    const { transport } = renderOnMock(
      <>
        <ProvidersPanel />
        <StageSwitch stage="speech" />
      </>,
      "ready",
    );
    const calls = record(transport);
    await screen.findByText("Add a Provider");
    await user.selectOptions(screen.getByRole("combobox", { name: "Provider preset" }), "custom");
    await user.type(screen.getByRole("textbox", { name: "Provider name" }), "Ollama");
    await user.type(screen.getByRole("textbox", { name: "Base URL" }), "http://localhost:11434/v1");
    await user.type(screen.getByLabelText("Key"), "k");
    await user.click(screen.getByRole("button", { name: "Add" }));
    await screen.findByText("Custom · http://localhost:11434/v1");

    await user.click(screen.getByRole("button", { name: "In the Cloud" }));
    await user.selectOptions(screen.getByRole("combobox", { name: "Speech Provider" }), "custom-2");
    expect(
      await screen.findByText(/Couldn't list models \(couldn't list models: the Provider doesn't offer a model list\)\. Type the model name\./),
    ).toBeInTheDocument();

    await user.type(screen.getByRole("combobox", { name: "Speech model" }), "whisper-local");
    await user.click(screen.getByRole("button", { name: "Use the Cloud" }));
    await user.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Send to Ollama" }));
    await waitFor(() =>
      expect(calls("providers.setStage")).toEqual([
        { stage: "speech", mode: "cloud", provider: "custom-2", model: "whisper-local" },
      ]),
    );
  });

  it("explains when the stage can't be loaded", async () => {
    renderOnMock(<StageSwitch stage="speech" />, "service-down");
    expect(await screen.findByText(/Cloud models unavailable:/)).toBeInTheDocument();
  });
});

describe("Writing cleanup", () => {
  it("shows Basic and Smart and reports a pick", async () => {
    const user = userEvent.setup();
    const picked: boolean[] = [];
    renderOnMock(
      <WritingPanel cleanupLLM={false} onPickCleanup={(s) => void picked.push(s)} />,
      "ready",
    );
    expect(screen.getByRole("radio", { name: /Basic/ })).toHaveAttribute("aria-checked", "true");
    expect(screen.getByText("Choosing the Cloud turns on Smart cleanup; no GPU is needed.")).toBeInTheDocument();
    await user.click(screen.getByRole("radio", { name: /Smart/ }));
    await user.click(screen.getByRole("radio", { name: /Basic/ })); // already picked: nothing
    expect(picked).toEqual([true]);
    expect(await screen.findByRole("group", { name: "Cleanup model location" })).toBeInTheDocument();
  });

  it("shows the Smart status and the llama-server hint", () => {
    renderOnMock(
      <WritingPanel cleanupLLM cleanupStatus="llama-server not installed" onPickCleanup={() => {}} />,
      "ready",
    );
    expect(screen.getByText("llama-server not installed")).toBeInTheDocument();
    expect(screen.getByText("make llama")).toBeInTheDocument();
  });
});
