// Dictionary: words the speech model should favour, each with a Recognition strength.
import { svc, el, icon, ICONS, toast, deferred, flushPending, seg, note, empty, errText } from "./ui.js";
import { boostOf, strengthOf } from "./logic.js";

const STRENGTHS = [["normal", "Normal"], ["strong", "Strong"], ["strongest", "Strongest"]];
const hidden = new Set();

export async function renderDictionary(main) {
  let words, models;
  try {
    [words, models] = await Promise.all([svc("Dictionary"), svc("Models").catch(() => [])]);
  } catch (e) {
    main.replaceChildren(empty("Couldn't load the dictionary", errText(e)));
    return;
  }
  words = words.filter(w => !hidden.has(w.phrase));
  const model = models.find(m => m.selected);
  const input = el("input", { placeholder: "Add a word or phrase, e.g. Kubernetes", "aria-label": "New word or phrase" });
  const add = async () => {
    const p = input.value.trim();
    if (!p) return;
    await flushPending(); // a word removed moments ago must be gone before it is re-added
    try { await svc("AddWord", p, 0); toast("Added “" + p + "”"); renderDictionary(main); }
    catch (e) { toast(errText(e)); }
  };
  input.onkeydown = e => { if (e.key === "Enter") add(); };

  const modelNote = !model ? "" : model.streaming
    ? note("sage", "Your speech model, " + model.name + ", uses these words.", "check")
    : note("apr", "Your speech model, " + model.name + ", ignores the dictionary. Models with live text use it; switch in Settings › Models.", "info");

  main.replaceChildren(
    el("h1", { textContent: "Dictionary" }),
    el("p", { class: "lede", textContent: "Names, jargon and product terms you want recognized correctly." }),
    el("div", { class: "adder" }, el("label", { class: "field" }, input),
      el("button", { class: "btn primary", textContent: "Add", onclick: add })),
    modelNote,
    ...(words.length ? [
      el("div", { class: "list-head" },
        el("h2", { class: "group", textContent: words.length + (words.length === 1 ? " word" : " words") }),
        el("span", { class: "hint faint", style: "font-size:12px", textContent: "Recognition strength" })),
      el("div", { class: "card" }, words.map(w => wordRow(w, main))),
      el("p", { class: "hint", style: "margin:14px 4px 0;line-height:1.5" },
        el("b", { textContent: "Normal" }), " works for most words. Raise it only if a word is still missed: the stronger it is, the more likely it appears when you didn't say it."),
    ] : [empty("Your dictionary is empty", "Add names and terms the speech model gets wrong.")]));
  setTimeout(() => input.focus());
}

function wordRow(w, main) {
  const setStrength = s => svc("EditWord", w.phrase, w.phrase, boostOf(s)).then(() => { w.boost = boostOf(s); }, e => toast(errText(e)));
  return el("div", { class: "word" },
    el("span", { textContent: w.phrase }),
    seg(STRENGTHS, strengthOf(w.boost), setStrength, "Recognition strength for " + w.phrase, true),
    el("button", { class: "ghost", "aria-label": "Remove " + w.phrase, onclick: () => deferred("Removed “" + w.phrase + "”", {
      hide: () => { hidden.add(w.phrase); renderDictionary(main); },
      restore: () => { hidden.delete(w.phrase); renderDictionary(main); },
      commit: () => svc("RemoveWord", w.phrase).catch(e => toast(errText(e))).finally(() => hidden.delete(w.phrase)),
    }) }, icon(ICONS.x)));
}
