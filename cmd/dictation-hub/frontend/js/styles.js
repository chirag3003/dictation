// Styles: how text reads in each App. Edits save on their own.
import { svc, el, icon, ICONS, toast, seg, note, empty, ask, errText } from "./ui.js";
import { structureOf, structureFlags } from "./logic.js";

const STRUCTURE = [["none", "None"], ["paras", "Paragraphs & lists"], ["short", "Short paragraphs"]];
const STRUCT_HINT = { none: "Text stays as one block, the way you said it.", paras: "Spoken lists become bullets; long messages get paragraphs. Never in terminals.", short: "A sentence or two per paragraph, as in a social post." };
const WORDING = [["keep", "Keep my words"], ["rephrase", "May rephrase"]];
const WORD_HINT = { keep: "Fixes grammar and punctuation, but keeps your phrasing.", rephrase: "May reword for clarity. Never adds anything you didn't say." };

let styles = [], active = true, apps = [], sel = "", customOpen = false, saveTimer, savedEl;
let main;

export async function renderStyles(m) {
  main = m;
  if (saveTimer) await save(true); // reloading would drop an edit still waiting to save
  try {
    const [page, a] = await Promise.all([svc("Styles"), apps.length ? apps : svc("InstalledApps")]);
    styles = page.styles; active = page.active; apps = a;
  } catch (e) {
    main.replaceChildren(empty("Couldn't load Styles", errText(e)));
    return;
  }
  if (!styles.some(s => s.id === sel)) sel = styles[0]?.id || "";
  draw();
}

const appName = id => (apps.find(a => a.id === id || a.wmClass === id) || {}).name || id;
const matchLabel = m => appName(m.app) + (m.title ? " · " + m.title : "");
const plain = s => ({ id: s.id, name: s.name, matches: s.matches, instructions: s.instructions, examples: s.examples,
  formatting: s.formatting, mayRewrite: s.mayRewrite, shortParagraphs: s.shortParagraphs });

// save writes every Style a moment after the last edit.
function save(now = false) {
  clearTimeout(saveTimer);
  if (savedEl) savedEl.textContent = "Saving…";
  const run = async () => {
    try {
      const r = await svc("SaveStyles", styles.map(plain));
      if (savedEl) savedEl.replaceChildren(icon(ICONS.check, 13), " Saved");
      if (r.note) toast(r.note);
    } catch (e) {
      if (savedEl) savedEl.textContent = "Not saved";
      toast(errText(e));
    }
  };
  if (now) { saveTimer = null; return run(); }
  saveTimer = setTimeout(() => { saveTimer = null; run(); }, 600);
}

function draw() {
  const s = styles.find(x => x.id === sel);
  main.replaceChildren(
    el("h1", { textContent: "Styles" }),
    el("p", { class: "lede", textContent: "How your text reads in each app. When several Styles match, the higher one wins." }),
    active ? "" : note("apr", "Styles need Smart cleanup, which is off. Turn it on in Settings › Writing.", "info"),
    el("div", { class: "styles" }, list(), s ? editor(s) : ""));
}

function list() {
  let dragFrom = -1;
  const cards = styles.map((s, i) => {
    const fixed = s.id === "default";
    const c = el("button", { class: "scard", "aria-current": String(s.id === sel), draggable: !fixed, onclick: () => { sel = s.id; draw(); } },
      fixed ? el("span", { class: "grip" }) : el("span", { class: "grip", title: "Drag to reorder" }, icon(ICONS.grip)),
      el("span", {}, el("span", { class: "n", textContent: s.name + (s.modified ? " ·" : "") }),
        el("small", { textContent: fixed ? "Everywhere else" : (s.matches.map(matchLabel).join(", ") || "No apps yet") })));
    if (!fixed) {
      c.ondragstart = e => { dragFrom = i; e.dataTransfer.setData("text/plain", s.id); };
      c.ondragover = e => { if (dragFrom >= 0) { e.preventDefault(); c.classList.add("drag-over"); } };
      c.ondragleave = () => c.classList.remove("drag-over");
      c.ondrop = e => {
        e.preventDefault();
        if (dragFrom < 0 || dragFrom === i) return;
        const [m] = styles.splice(dragFrom, 1);
        styles.splice(i, 0, m);
        save(true); draw();
      };
    }
    return c;
  });
  return el("div", { class: "slist" }, cards,
    el("button", { class: "dashed", textContent: "+ New Style", onclick: async () => {
      try { sel = await svc("AddStyle", "New Style"); customOpen = true; } catch (e) { toast(errText(e)); }
      renderStyles(main);
    } }));
}

function editor(s) {
  const isDefault = s.id === "default";
  savedEl = el("span", { class: "saved" });
  const name = el("input", { value: s.name, "aria-label": "Style name", oninput: () => { s.name = name.value; save(); } });
  const tryIn = el("textarea", { placeholder: "Type something as if spoken: um so i think we should ship it on friday" });
  const tryOut = el("div", { class: "tryout", hidden: true });

  const chips = isDefault ? [el("span", { class: "app-chip", style: "padding-right:10px", textContent: "Everywhere no other Style matches" })] :
    s.matches.map((m, i) => el("span", { class: "app-chip" }, matchLabel(m),
      el("button", { "aria-label": "Remove " + matchLabel(m), onclick: () => { s.matches.splice(i, 1); save(); draw(); } }, icon(ICONS.x, 12))));
  const picker = el("select", { "aria-label": "Add an app", onchange: () => {
    if (!picker.value) return;
    s.matches.push({ app: picker.value, title: "" }); save(); draw();
  } }, el("option", { value: "", textContent: "+ Add app…" }), apps.map(a => el("option", { value: a.id, textContent: a.name })));

  return el("section", { class: "card editor" },
    el("div", { class: "editor-head" }, name, savedEl),
    ...s.warnings.map(w => note("apr", w, "info")),
    el("span", { class: "lbl", textContent: "Used in" }),
    el("div", { class: "apps" }, chips, isDefault ? "" : picker),
    el("span", { class: "lbl", textContent: "Structure" }),
    seg(STRUCTURE, structureOf(s), v => { Object.assign(s, structureFlags(v)); hintS.textContent = STRUCT_HINT[v]; save(); }, "Structure"),
    (hintS = el("div", { class: "subhint", textContent: STRUCT_HINT[structureOf(s)] })),
    el("span", { class: "lbl", textContent: "Wording" }),
    seg(WORDING, s.mayRewrite ? "rephrase" : "keep", v => { s.mayRewrite = v === "rephrase"; hintW.textContent = WORD_HINT[v]; save(); }, "Wording"),
    (hintW = el("div", { class: "subhint", textContent: WORD_HINT[s.mayRewrite ? "rephrase" : "keep"] })),
    el("button", { class: "disclose", "aria-expanded": String(customOpen), onclick: () => { customOpen = !customOpen; draw(); } },
      "Customize", el("span", { textContent: customOpen ? "Hide" : "Instructions, examples, window titles" })),
    customOpen ? custom(s, isDefault) : "",
    el("span", { class: "lbl", textContent: "Try it" }),
    tryIn,
    el("div", { class: "editor-foot" },
      el("button", { class: "btn", textContent: "Run through this Style", onclick: async () => {
        tryOut.hidden = false; tryOut.textContent = "Running…";
        try {
          const r = await svc("TryStyle", plain(s), tryIn.value);
          tryOut.textContent = r.text + (r.verdict === "accepted" ? "" : "\n\n(Kept the Basic cleanup text: the AI changed too much.)");
        } catch (e) { tryOut.textContent = errText(e); }
      } }),
      el("span", { class: "spacer" }),
      s.builtin ? el("button", { class: "btn", textContent: "Reset to original", disabled: !s.modified, onclick: async () => {
        if (!await ask("Reset " + s.name + "?", "Your changes to this Style will be replaced by the version Dictation ships with.", "Reset")) return;
        try { await svc("ResetStyle", s.id); toast("Reset"); } catch (e) { toast(errText(e)); }
        renderStyles(main);
      } }) : el("button", { class: "btn danger", textContent: "Delete Style", onclick: async () => {
        if (!await ask("Delete " + s.name + "?", "Apps it applied to will use the next matching Style.", "Delete", true)) return;
        try { await svc("DeleteStyle", s.id); toast("Deleted"); } catch (e) { toast(errText(e)); }
        renderStyles(main);
      } })),
    tryOut);
}
let hintS, hintW;

function custom(s, isDefault) {
  const instr = el("textarea", { value: s.instructions, placeholder: "How text should read here, e.g. “Casual, no trailing period.”", oninput: () => { s.instructions = instr.value; save(); } });
  const examples = s.examples.map((x, i) => {
    const a = el("textarea", { value: x.spoken, placeholder: "You say", "aria-label": "You say", oninput: () => { x.spoken = a.value; save(); } });
    const b = el("textarea", { value: x.expected, placeholder: "You get", "aria-label": "You get", oninput: () => { x.expected = b.value; save(); } });
    return el("div", { class: "pair" }, a, b, el("button", { class: "ghost", "aria-label": "Remove example", onclick: () => { s.examples.splice(i, 1); save(); draw(); } }, icon(ICONS.x)));
  });
  const titles = isDefault ? [] : s.matches.map(m => {
    const t = el("input", { class: "text", value: m.title || "", placeholder: "Any window", "aria-label": "Window title for " + appName(m.app), oninput: () => { m.title = t.value; save(); } });
    return el("div", { class: "pair" }, el("span", { style: "flex:0 0 160px;padding-top:9px;font-size:13px", textContent: appName(m.app) }), t);
  });
  return el("div", {},
    el("span", { class: "lbl", textContent: "Instructions" }), instr,
    el("span", { class: "lbl", textContent: "Examples" }), examples,
    el("button", { class: "btn sm", textContent: "Add example", onclick: () => { s.examples.push({ spoken: "", expected: "" }); save(); draw(); } }),
    titles.length ? [el("span", { class: "lbl", textContent: "Only when the window title contains" }), titles,
      el("div", { class: "subhint", textContent: "Use this for websites, e.g. Gmail in Firefox. A title match beats an app-only match." })] : "");
}
