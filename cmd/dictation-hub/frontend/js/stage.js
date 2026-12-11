// A stage's Local/Cloud switch with Provider and model pickers, and the
// one-time consent dialog. The same component serves the Speech and
// Cleanup stages; the service says what each stage sends.
import { svc, el, toast, seg, ask, errText, note } from "./ui.js";
import { cloudStageError, needsConsent, modelFor } from "./logic.js";

// consentDialog asks, once per Provider and stage, to send the stage's
// data to the Provider. Resolves to true when the user agrees.
export async function consentDialog(page, providerName) {
  return ask("Send to " + providerName + "?",
    page.whatIsSent + " Dictation stops being fully offline for the " + page.label.toLowerCase() +
    " model. You can switch back to Local at any time.", "Send to " + providerName);
}

// stageSwitch renders a stage's switch; onChange runs after it is saved.
export async function stageSwitch(stage, onChange = () => {}) {
  const box = el("div", { class: "card", style: "padding:16px 20px" });
  let page;
  try { page = await svc("StagePage", stage); }
  catch (e) { box.replaceChildren(note("apr", "Cloud models unavailable: " + errText(e), "info")); return box; }
  const redraw = async () => { box.replaceWith(await stageSwitch(stage, onChange)); onChange(); };

  const save = async (mode, providerId, model) => {
    if (mode === "cloud") {
      const bad = cloudStageError({ provider: providerId, model });
      if (bad) { toast(bad); return; }
      const p = page.providers.find(x => x.id === providerId);
      if (needsConsent(page, providerId)) {
        if (!await consentDialog(page, p.name)) return;
        try { await svc("GiveStageConsent", stage, providerId); } catch (e) { toast(errText(e)); return; }
      }
    }
    try {
      const r = await svc("SetStage", stage, mode, providerId || "", (model || "").trim());
      toast(mode === "cloud" ? page.label + " now runs in the Cloud. " + r.note : page.label + " runs on this computer. " + r.note);
      await redraw();
    } catch (e) { toast(errText(e)); }
  };

  const cloudBox = el("div", { style: "display:flex;flex-direction:column;gap:8px;margin-top:12px" });
  const modeSeg = seg([["local", "On this computer"], ["cloud", "In the Cloud"]], page.mode, m => {
    if (m === "local") { if (page.mode !== "local") save("local", page.provider, page.model); cloudBox.hidden = true; }
    else cloudBox.hidden = false;
  }, page.label + " model location");
  cloudBox.hidden = page.mode !== "cloud";

  if (!page.providers.length) {
    cloudBox.append(el("p", { class: "hint", textContent: "Add a Provider with your key on Settings → Providers first." }));
  } else {
    const pick = el("select", { "aria-label": page.label + " Provider", style: "width:auto;height:36px" },
      page.providers.map(p => el("option", { value: p.id, textContent: p.name + (p.name === p.presetName ? "" : " (" + p.presetName + ")") })));
    pick.value = page.provider && page.providers.some(p => p.id === page.provider) ? page.provider : page.providers[0].id;
    const listId = "models-" + stage;
    const list = el("datalist", { id: listId });
    const model = el("input", { "aria-label": page.label + " model", placeholder: "Model", list: listId, autocomplete: "off" });
    model.setAttribute("list", listId);
    const modelHint = el("p", { class: "hint", style: "margin:0" });
    const loadModels = async () => {
      model.value = modelFor(page, pick.value);
      list.replaceChildren();
      modelHint.textContent = "Loading the Provider's models…";
      try {
        const ms = await svc("ProviderModels", pick.value, stage);
        list.replaceChildren(...ms.map(m => el("option", { value: m })));
        modelHint.textContent = ms.length ? "Pick from " + ms.length + " models, or type a name." : "The Provider listed no models; type the model name.";
      } catch (e) { modelHint.textContent = "Couldn't list models (" + errText(e) + "). Type the model name."; }
    };
    pick.onchange = loadModels;
    const use = el("button", { class: "btn primary", textContent: page.mode === "cloud" ? "Save" : "Use the Cloud",
      onclick: () => save("cloud", pick.value, model.value) });
    cloudBox.append(
      el("div", { style: "display:flex;gap:8px;flex-wrap:wrap;align-items:center" }, pick,
        el("label", { class: "field", style: "flex:1;min-width:200px" }, model, list), use),
      modelHint);
    if (!cloudBox.hidden) loadModels(); else modeSeg.addEventListener("click", () => { if (!cloudBox.hidden && !list.children.length) loadModels(); });
  }
  const status = page.mode === "cloud" && page.status
    ? el("span", { class: "chip " + (/^ready/.test(page.status) ? "sage" : "rose"), title: page.status,
      textContent: /^ready/.test(page.status) ? "Cloud ready" : page.status.replace(/^error: /, "Last error: ") }) : "";
  box.replaceChildren(
    el("div", { style: "display:flex;gap:12px;align-items:center;flex-wrap:wrap" },
      el("b", { textContent: page.label + " model" }), modeSeg, status),
    cloudBox);
  return box;
}
