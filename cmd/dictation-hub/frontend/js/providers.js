// Providers: services the user set up, with their own key, to run Cloud models.
// Keys go to the service once, for the keyring, and never come back.
import { svc, el, icon, ICONS, toast, note, empty, errText, ask } from "./ui.js";
import { defaultProviderName, providerFormError } from "./logic.js";

export async function renderProviders(main, opts = {}) {
  let page;
  try {
    page = await svc("ProvidersPage");
  } catch (e) {
    main.replaceChildren(empty("Couldn't load your Providers", errText(e)));
    return;
  }
  const status = el("div");
  const show = (r) => status.replaceChildren(r.warning ? note("apr", r.warning, "info") : note("sage", r.note || "Saved", "check"));
  if (opts.result) show(opts.result);
  main.replaceChildren(
    el("h1", { textContent: "Providers" }),
    el("p", { class: "lede", textContent: "Services that can run the speech or cleanup model in the cloud, with your own key. Keys are kept in your desktop keyring, never in the settings file. Nothing is sent anywhere until you choose a Provider for a model." }),
    status,
    page.providers.length
      ? el("div", { class: "card" }, page.providers.map(p => providerRow(p, main, show)))
      : empty("No Providers yet", "Dictation runs fully offline. Add a Provider below to use cloud models."),
    el("h2", { class: "group", style: "margin-top:24px", textContent: "Add a Provider" }),
    addForm(page, main));
}

function providerRow(p, main, show) {
  const busy = async (btn, f) => { btn.disabled = true; try { await f(); } finally { btn.disabled = false; } };
  const test = el("button", { class: "btn sm", textContent: "Test" });
  test.onclick = () => busy(test, async () => {
    try { show(await svc("TestProvider", p.id)); } catch (e) { toast(errText(e)); }
  });
  const keyInput = el("input", { type: "password", placeholder: "New key", "aria-label": "New key for " + p.name, autocomplete: "off" });
  const replaceBox = el("div", { class: "adder", hidden: true },
    el("label", { class: "field" }, keyInput),
    el("button", { class: "btn primary", textContent: "Save key", onclick: async () => {
      try { show(await svc("ReplaceProviderKey", p.id, keyInput.value)); keyInput.value = ""; replaceBox.hidden = true; }
      catch (e) { toast(errText(e)); }
    } }));
  const replace = el("button", { class: "btn sm", textContent: "Replace key", onclick: () => { replaceBox.hidden = !replaceBox.hidden; if (!replaceBox.hidden) keyInput.focus(); } });
  const remove = el("button", { class: "ghost", "aria-label": "Remove " + p.name, onclick: async () => {
    if (!await ask("Remove " + p.name + "?", "Its key is deleted from your keyring.", "Remove", true)) return;
    try { await svc("RemoveProvider", p.id); toast("Removed " + p.name); renderProviders(main); }
    catch (e) { toast(errText(e)); }
  } }, icon(ICONS.trash));
  return el("div", { class: "row" },
    el("div", { class: "label" }, el("div", {}, p.name),
      el("div", { class: "hint", textContent: p.presetName + (p.preset === "custom" ? " · " + p.baseUrl : "") })),
    el("div", { style: "display:flex;gap:8px;align-items:center" }, test, replace, remove),
    el("div", { style: "flex-basis:100%" }, replaceBox));
}

// addProviderCard is the add-a-Provider form on its own, for first-run setup;
// onAdded runs after a Provider is saved.
export async function addProviderCard(onAdded) {
  return addForm(await svc("ProvidersPage"), null, onAdded);
}

function addForm(page, main, onAdded = () => renderProviders(main)) {
  let preset = page.presets[0];
  const name = el("input", { placeholder: "Name", "aria-label": "Provider name" });
  const url = el("input", { placeholder: "Base URL, e.g. http://localhost:11434/v1", "aria-label": "Base URL" });
  const key = el("input", { type: "password", placeholder: "Key", "aria-label": "Key", autocomplete: "off" });
  const urlField = el("label", { class: "field" }, url);
  const recommend = el("p", { class: "hint", style: "margin:8px 4px 0" });
  const pick = el("select", { "aria-label": "Provider preset", style: "width:auto;height:40px" },
    page.presets.map(p => el("option", { value: p.id, textContent: p.name })));
  const choose = () => {
    preset = page.presets.find(p => p.id === pick.value);
    name.value = defaultProviderName(preset, page.providers);
    urlField.hidden = !preset.needsUrl;
    recommend.textContent = preset.needsUrl ? "Any service that speaks the OpenAI API, including Ollama or LM Studio on this computer."
      : preset.speech || preset.cleanup ? "Recommended models: " + [preset.speech, preset.cleanup].filter(Boolean).join(" for speech, ") + " for cleanup."
      : "You'll pick models from " + preset.name + "'s list.";
  };
  pick.onchange = choose;
  choose();
  const add = el("button", { class: "btn primary", textContent: "Add" });
  add.onclick = async () => {
    const form = { name: name.value, key: key.value, url: url.value };
    const bad = providerFormError(preset, form);
    if (bad) { toast(bad); return; }
    add.disabled = true;
    try {
      const r = await svc("AddProvider", preset.id, form.name.trim(), preset.needsUrl ? form.url.trim() : "", form.key);
      key.value = "";
      toast("Added " + form.name.trim());
      await onAdded(r);
    } catch (e) { toast(errText(e)); }
    finally { add.disabled = false; }
  };
  return el("div", { class: "card", style: "padding:16px 20px" },
    el("div", { style: "display:flex;gap:8px;flex-wrap:wrap" }, pick, el("label", { class: "field", style: "flex:1" }, name)),
    el("div", { style: "display:flex;flex-direction:column;gap:8px;margin-top:8px" }, urlField,
      el("div", { class: "adder", style: "margin:0" }, el("label", { class: "field" }, key), add)),
    recommend);
}
