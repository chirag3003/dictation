/**
 * Styles: how text reads in each App. Ported from the current Hub's
 * frontend/js/styles.js — same layout, wording and behaviour. Edits save
 * on their own 600 ms after the last change with a "Saved" note, and a
 * save still waiting flushes when the screen is left or the window closes.
 */
import { useCallback, useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useBeforeLeave } from "../../app/navigation";
import { onCloseRequested } from "../../app/lifecycle";
import { useConfirm } from "../../components/ui/Dialog";
import { Icon } from "../../components/ui/Icon";
import { useToast } from "../../components/ui/Toast";
import { useCapabilities, useHub } from "../../hub/react";
import type { StyleExample, StyleMatch, StyleShape, StyleView } from "../../hub/contract";
import { structureFlags, structureOf, type Structure } from "../../lib/hub-logic/logic";
import css from "./Styles.module.css";

const STRUCTURE = [
  ["none", "None"],
  ["paras", "Paragraphs & lists"],
  ["short", "Short paragraphs"],
] as const;
const STRUCT_HINT: Record<Structure, string> = {
  none: "Text stays as one block, the way you said it.",
  paras: "Use paragraphs, bullets and numbered steps. Terminals get one line.",
  short: "A sentence or two per paragraph, as in a social post.",
};
const WORDING = [
  ["keep", "Keep my words"],
  ["rephrase", "May rephrase"],
] as const;
const WORD_HINT = {
  keep: "Fixes grammar and punctuation, but keeps your phrasing.",
  rephrase: "May reword for clarity. Never adds anything you didn't say.",
} as const;

const TRY_PLACEHOLDER = "Type something as if spoken: um so i think we should ship it on friday";
const MATCH_PLACEHOLDER = "Any window, or a website such as Gmail";
const REJECTED_NOTE = "\n\n(Kept the Basic cleanup text: the AI changed too much.)";

const errText = (e: unknown): string => String(e instanceof Error ? e.message : e);

/** The Style fields the engine stores (the view's extras are computed). */
const plain = (s: StyleView): StyleShape => ({
  id: s.id,
  name: s.name,
  matches: s.matches,
  instructions: s.instructions,
  examples: s.examples,
  formatting: s.formatting,
  mayRewrite: s.mayRewrite,
  shortParagraphs: s.shortParagraphs,
});

type SaveNote = "saving" | "saved" | "error" | null;
type TryOut = { text: string } | "running" | null;

export function StylesScreen() {
  const api = useHub();
  const capabilities = useCapabilities();
  const confirm = useConfirm();
  const toast = useToast();

  const [styles, setStyles] = useState<StyleView[] | null>(null);
  const [active, setActive] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [sel, setSel] = useState("");
  const [customOpen, setCustomOpen] = useState(false);
  const [note, setNote] = useState<SaveNote>(null);
  const [tryIn, setTryIn] = useState("");
  const [tryOut, setTryOut] = useState<TryOut>(null);
  const [dragOver, setDragOver] = useState<string | null>(null);

  // The list being edited is the one source of truth for saves, so the
  // debounced save always sends the latest edit.
  const listRef = useRef<StyleView[]>([]);
  const saveTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  const applyList = (next: StyleView[]) => {
    listRef.current = next;
    setStyles(next);
  };

  const runSave = useCallback(async () => {
    setNote("saving");
    try {
      const r = await api.styles.save({ styles: listRef.current.map(plain) });
      setNote("saved");
      if (r.note) toast.show(r.note);
    } catch (e) {
      setNote("error");
      toast.show(errText(e));
    }
  }, [api, toast]);

  /** Save every Style a moment after the last edit (the current Hub's 600 ms). */
  const scheduleSave = useCallback(() => {
    setNote("saving");
    if (saveTimer.current) clearTimeout(saveTimer.current);
    saveTimer.current = setTimeout(() => {
      saveTimer.current = null;
      void runSave();
    }, 600);
  }, [runSave]);

  /** Run a save still waiting; used before leaving the screen or closing. */
  const flushSave = useCallback(async () => {
    if (!saveTimer.current) return;
    clearTimeout(saveTimer.current);
    saveTimer.current = null;
    await runSave();
  }, [runSave]);

  useBeforeLeave(flushSave);
  useEffect(() => onCloseRequested(() => flushSave()), [flushSave]);
  useEffect(() => () => void (saveTimer.current && clearTimeout(saveTimer.current)), []);

  const load = useCallback(async () => {
    try {
      const page = await api.styles.list();
      listRef.current = page.styles;
      setStyles(page.styles);
      setActive(page.active);
      setLoadError(null);
      setSel((s) => (page.styles.some((x) => x.id === s) ? s : page.styles[0]?.id ?? ""));
      // A redraw starts the editor over: no saved note, nothing tried yet.
      setNote(null);
      setTryIn("");
      setTryOut(null);
    } catch (e) {
      setLoadError(errText(e));
    }
  }, [api]);

  useEffect(() => {
    void load();
  }, [load]);

  /** Redraw, like the current Hub: the tried text and the note start over. */
  const redraw = () => {
    setNote(null);
    setTryIn("");
    setTryOut(null);
  };

  const update = (fn: (list: StyleView[]) => StyleView[], now = false) => {
    applyList(fn(listRef.current));
    if (now) void runSave();
    else scheduleSave();
  };

  const patch = (p: Partial<StyleView>) =>
    update((list) => list.map((x) => (x.id === sel ? { ...x, ...p } : x)));

  const appsQuery = useQuery({
    queryKey: ["styles", "installed-apps"],
    queryFn: () => api.styles.installedApps(),
    enabled: capabilities.installedApps,
  });
  const apps = appsQuery.data ?? [];
  const appName = (id: string) => (apps.find((a) => a.id === id || a.wmClass === id) ?? { name: id }).name;

  const style = styles?.find((x) => x.id === sel) ?? null;

  const reload = async () => {
    await flushSave();
    await load();
  };

  const addStyle = async () => {
    try {
      const { id } = await api.styles.add({ name: "New Style" });
      setSel(id);
      setCustomOpen(true);
    } catch (e) {
      toast.show(errText(e));
    }
    await reload();
  };

  const deleteStyle = async () => {
    if (!style) return;
    if (
      !(await confirm({
        title: `Delete ${style.name}?`,
        body: "Apps it applied to will use the next matching Style.",
        okLabel: "Delete",
        danger: true,
      }))
    ) {
      return;
    }
    try {
      await api.styles.delete({ id: style.id });
      toast.show("Deleted");
    } catch (e) {
      toast.show(errText(e));
    }
    await reload();
  };

  const resetStyle = async () => {
    if (!style) return;
    if (
      !(await confirm({
        title: `Reset ${style.name}?`,
        body: "Your changes to this Style will be replaced by the version Dictation ships with.",
        okLabel: "Reset",
      }))
    ) {
      return;
    }
    try {
      await api.styles.reset({ id: style.id });
      toast.show("Reset");
    } catch (e) {
      toast.show(errText(e));
    }
    await reload();
  };

  const runTry = async () => {
    if (!style) return;
    setTryOut("running");
    try {
      const r = await api.styles.try({ style: plain(style), text: tryIn });
      setTryOut({ text: r.text + (r.verdict === "accepted" ? "" : REJECTED_NOTE) });
    } catch (e) {
      setTryOut({ text: errText(e) });
    }
  };

  // Drag to reorder; only the drop changes anything (save at once, like
  // the current Hub). Dragging never selects a card.
  const dragFrom = useRef<string | null>(null);

  const dropOn = (id: string) => {
    setDragOver(null);
    const from = dragFrom.current;
    dragFrom.current = null;
    if (from === null || from === id) return;
    update((list) => {
      const next = [...list];
      const i = next.findIndex((x) => x.id === from);
      const j = next.findIndex((x) => x.id === id);
      if (i < 0 || j < 0) return list;
      const [moved] = next.splice(i, 1);
      next.splice(j, 0, moved);
      return next;
    }, true);
    redraw();
  };

  if (loadError !== null) {
    return (
      <div className={css.empty}>
        <strong>Couldn't load Styles</strong>
        {loadError}
      </div>
    );
  }

  return (
    <>
      <h1>Styles</h1>
      <p className="lede">
        How your text reads in each app. When several Styles match, the higher one wins.
      </p>
      {styles !== null && !active && (
        <div className={`${css.note} ${css.apr}`}>
          <Icon name="info" size={16} />
          <span>Styles need Smart cleanup, which is off. Turn it on in Settings › Writing.</span>
        </div>
      )}
      {styles !== null && (
        <div className={css.styles}>
          <div className={css.slist}>
            {styles.map((s) => {
              const fixed = s.id === "default";
              return (
                <button
                  key={s.id}
                  type="button"
                  className={`${css.scard}${dragOver === s.id ? ` ${css.dragOver}` : ""}`}
                  aria-current={s.id === sel ? "true" : "false"}
                  draggable={!fixed}
                  onClick={() => {
                    setSel(s.id);
                    redraw();
                  }}
                  onDragStart={(e) => {
                    dragFrom.current = s.id;
                    e.dataTransfer?.setData("text/plain", s.id);
                  }}
                  onDragOver={(e) => {
                    if (dragFrom.current !== null) {
                      e.preventDefault();
                      setDragOver(s.id);
                    }
                  }}
                  onDragLeave={() => setDragOver(null)}
                  onDrop={(e) => {
                    e.preventDefault();
                    dropOn(s.id);
                  }}
                >
                  {fixed ? (
                    <span className={css.grip} />
                  ) : (
                    <span className={css.grip} title="Drag to reorder">
                      <Icon name="grip" />
                    </span>
                  )}
                  <span className={css.n}>{s.name + (s.modified ? " ·" : "")}</span>
                </button>
              );
            })}
            <button type="button" className={css.dashed} onClick={addStyle}>
              + New Style
            </button>
          </div>
          {style && (
            <StyleEditor
              key={style.id}
              style={style}
              note={note}
              customOpen={customOpen}
              tryIn={tryIn}
              tryOut={tryOut}
              canPickApps={capabilities.installedApps}
              apps={apps}
              appName={appName}
              onName={(name) => patch({ name })}
              onMatch={(i, m) =>
                patch({
                  matches: style.matches.map((x, j) => (j === i ? m : x)),
                })
              }
              onMatches={(matches) => {
                patch({ matches });
                redraw();
              }}
              onInstructions={(instructions) => patch({ instructions })}
              onExamples={(examples) => patch({ examples })}
              onExample={(i, x) =>
                patch({
                  examples: style.examples.map((e, j) => (j === i ? x : e)),
                })
              }
              onStructure={(v) => patch(structureFlags(v))}
              onWording={(v) => patch({ mayRewrite: v === "rephrase" })}
              onCustom={(open) => {
                setCustomOpen(open);
                redraw();
              }}
              onTryIn={setTryIn}
              onRunTry={runTry}
              onDelete={deleteStyle}
              onReset={resetStyle}
            />
          )}
        </div>
      )}
    </>
  );
}

interface EditorProps {
  style: StyleView;
  note: SaveNote;
  customOpen: boolean;
  tryIn: string;
  tryOut: TryOut;
  canPickApps: boolean;
  apps: { id: string; name: string; wmClass: string }[];
  appName(id: string): string;
  onName(name: string): void;
  onMatch(i: number, m: StyleMatch): void;
  onMatches(matches: StyleMatch[]): void;
  onInstructions(text: string): void;
  onExamples(examples: StyleExample[]): void;
  onExample(i: number, x: StyleExample): void;
  onStructure(v: Structure): void;
  onWording(v: "keep" | "rephrase"): void;
  onCustom(open: boolean): void;
  onTryIn(text: string): void;
  onRunTry(): void;
  onDelete(): void;
  onReset(): void;
}

function StyleEditor(p: EditorProps) {
  const s = p.style;
  const isDefault = s.id === "default";
  const matchLabel = (m: StyleMatch) => p.appName(m.app) + (m.title ? " · " + m.title : "");

  return (
    <section className={`${css.card} ${css.editor}`}>
      <div className={css.editorHead}>
        <input
          value={s.name}
          aria-label="Style name"
          onChange={(e) => p.onName(e.target.value)}
        />
        <span className={css.saved}>
          {p.note === "saving" && "Saving…"}
          {p.note === "saved" && (
            <>
              <Icon name="check" size={13} />
              {" Saved"}
            </>
          )}
          {p.note === "error" && "Not saved"}
        </span>
      </div>
      {s.warnings.map((w) => (
        <div key={w} className={`${css.note} ${css.apr}`}>
          <Icon name="info" size={16} />
          <span>{w}</span>
        </div>
      ))}
      <span className={css.lbl}>Used in</span>
      <div className={css.matches}>
        {isDefault ? (
          <span className={css.appChip} style={{ paddingRight: 10 }}>
            Everywhere no other Style matches
          </span>
        ) : (
          s.matches.map((m, i) => (
            <div key={`${m.app}-${i}`} className={css.match}>
              <span className={css.matchApp}>{p.appName(m.app)}</span>
              <input
                className={css.text}
                value={m.title}
                placeholder={MATCH_PLACEHOLDER}
                aria-label={"Website or window title for " + p.appName(m.app)}
                onChange={(e) => p.onMatch(i, { ...m, title: e.target.value })}
              />
              <button
                type="button"
                className={css.ghost}
                aria-label={"Remove " + matchLabel(m)}
                onClick={() => p.onMatches(s.matches.filter((_, j) => j !== i))}
              >
                <Icon name="x" />
              </button>
            </div>
          ))
        )}
        {!isDefault && p.canPickApps && (
          <select
            className={css.select}
            aria-label="Add an app"
            value=""
            onChange={(e) => {
              if (!e.target.value) return;
              p.onMatches([...s.matches, { app: e.target.value, title: "" }]);
            }}
          >
            <option value="">+ Add app…</option>
            {p.apps.map((a) => (
              <option key={a.id} value={a.id}>
                {a.name}
              </option>
            ))}
          </select>
        )}
      </div>
      {!isDefault && (
        <div className={css.subhint}>
          For a browser, type the website (it is matched against the window title). A website match
          beats an app-only match.
        </div>
      )}
      <span className={css.lbl}>Structure</span>
      <Seg
        label="Structure"
        options={STRUCTURE}
        current={structureOf(s)}
        onPick={p.onStructure}
      />
      <div className={css.subhint}>{STRUCT_HINT[structureOf(s)]}</div>
      <span className={css.lbl}>Wording</span>
      <Seg
        label="Wording"
        options={WORDING}
        current={s.mayRewrite ? "rephrase" : "keep"}
        onPick={p.onWording}
      />
      <div className={css.subhint}>{WORD_HINT[s.mayRewrite ? "rephrase" : "keep"]}</div>
      <button
        type="button"
        className={css.disclose}
        aria-expanded={p.customOpen}
        onClick={() => p.onCustom(!p.customOpen)}
      >
        Customize
        <span>{p.customOpen ? "Hide" : "Instructions and examples"}</span>
      </button>
      {p.customOpen && (
        <div>
          <span className={css.lbl}>Instructions</span>
          <textarea
            className={css.textarea}
            value={s.instructions}
            placeholder="How text should read here, e.g. “Casual, no trailing period.”"
            onChange={(e) => p.onInstructions(e.target.value)}
          />
          <span className={css.lbl}>Examples</span>
          {s.examples.map((x, i) => (
            <div key={i} className={css.pair}>
              <textarea
                className={css.textarea}
                value={x.spoken}
                placeholder="You say"
                aria-label="You say"
                onChange={(e) => p.onExample(i, { ...x, spoken: e.target.value })}
              />
              <textarea
                className={css.textarea}
                value={x.expected}
                placeholder="You get"
                aria-label="You get"
                onChange={(e) => p.onExample(i, { ...x, expected: e.target.value })}
              />
              <button
                type="button"
                className={css.ghost}
                aria-label="Remove example"
                onClick={() => p.onExamples(s.examples.filter((_, j) => j !== i))}
              >
                <Icon name="x" />
              </button>
            </div>
          ))}
          <button
            type="button"
            className={`${css.btn} ${css.sm}`}
            onClick={() => p.onExamples([...s.examples, { spoken: "", expected: "" }])}
          >
            Add example
          </button>
        </div>
      )}
      <span className={css.lbl}>Try it</span>
      <textarea
        className={css.textarea}
        value={p.tryIn}
        placeholder={TRY_PLACEHOLDER}
        onChange={(e) => p.onTryIn(e.target.value)}
      />
      <div className={css.editorFoot}>
        <button type="button" className={css.btn} onClick={p.onRunTry}>
          Run through this Style
        </button>
        <span className={css.spacer} />
        {s.builtin ? (
          <button
            type="button"
            className={css.btn}
            disabled={!s.modified}
            onClick={p.onReset}
          >
            Reset to original
          </button>
        ) : (
          <button type="button" className={`${css.btn} ${css.danger}`} onClick={p.onDelete}>
            Delete Style
          </button>
        )}
      </div>
      <div className={css.tryout} hidden={p.tryOut === null}>
        {p.tryOut === "running" ? "Running…" : p.tryOut?.text}
      </div>
    </section>
  );
}

/** A segmented control; options are [value, label] pairs. */
function Seg<T extends string>({
  label,
  options,
  current,
  onPick,
}: {
  label: string;
  options: readonly (readonly [T, string])[];
  current: T;
  onPick(v: T): void;
}) {
  return (
    <div className={css.seg} role="group" aria-label={label}>
      {options.map(([v, l]) => (
        <button
          key={v}
          type="button"
          aria-pressed={v === current}
          onClick={() => onPick(v)}
        >
          {l}
        </button>
      ))}
    </div>
  );
}
