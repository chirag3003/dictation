/**
 * Dictionary: words the speech model should favour, each with a
 * Recognition strength. Ported from the current Hub's
 * cmd/dictation-hub/frontend/js/dictionary.js: same copy, same order,
 * same behaviour (add with Normal, edit the phrase, change the strength,
 * remove with 5 s Undo through the shared Undo provider).
 */
import { useEffect, useRef, useState, type KeyboardEvent } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useDictionary, useHub, useModels } from "../../hub/react";
import type { DictEntry, SpeechModel } from "../../hub/contract";
import { boostOf, strengthOf, type Strength } from "../../lib/hub-logic/logic";
import { Icon } from "../../components/ui/Icon";
import { useToast } from "../../components/ui/Toast";
import { useUndo } from "../../components/ui/Undo";
import styles from "./DictionaryScreen.module.css";

const STRENGTHS: [Strength, string][] = [
  ["normal", "Normal"],
  ["strong", "Strong"],
  ["strongest", "Strongest"],
];

const errText = (e: unknown) => String((e as Error)?.message || e);

export function DictionaryScreen() {
  const api = useHub();
  const qc = useQueryClient();
  const toast = useToast();
  const undo = useUndo();
  const words = useDictionary();
  const models = useModels();
  const [hidden, setHidden] = useState<ReadonlySet<string>>(() => new Set());
  const adder = useRef<HTMLInputElement>(null);

  useEffect(() => adder.current?.focus(), []);

  if (words.isError) return <Empty title="Couldn't load the dictionary" detail={errText(words.error)} />;
  if (!words.data) return null;

  const shown = words.data.filter((w) => !hidden.has(w.phrase));
  const model = (models.data ?? []).find((m) => m.selected);
  const refresh = () => qc.invalidateQueries({ queryKey: ["dictionary"] });
  // Update the cached list in place, taking the freshest entries (a refresh
  // may have replaced them since this closure was made).
  const put = (update: (entries: DictEntry[]) => DictEntry[]) =>
    qc.setQueryData<DictEntry[]>(["dictionary", "list"], (entries) => (entries ? update(entries) : entries));

  const add = async () => {
    const phrase = adder.current?.value.trim() ?? "";
    if (!phrase) return;
    await undo.flush(); // a word removed moments ago must be gone before it is re-added
    try {
      const r = await api.dictionary.add({ phrase, boost: 0 });
      toast.show(`Added “${phrase}”`);
      if (r.note) toast.show(r.note);
      if (adder.current) adder.current.value = "";
      await refresh();
    } catch (e) {
      toast.show(errText(e));
    }
  };

  const setStrength = async (w: DictEntry, strength: Strength) => {
    try {
      const r = await api.dictionary.edit({ old: w.phrase, phrase: w.phrase, boost: boostOf(strength) });
      if (r.note) toast.show(r.note);
      put((entries) => entries.map((e) => (e.phrase === w.phrase ? { ...e, boost: boostOf(strength) } : e)));
    } catch (e) {
      toast.show(errText(e));
    }
  };

  const rename = async (w: DictEntry, phrase: string) => {
    const next = phrase.trim();
    if (!next || next === w.phrase) return;
    try {
      const r = await api.dictionary.edit({ old: w.phrase, phrase: next, boost: w.boost });
      if (r.note) toast.show(r.note);
      await refresh();
    } catch (e) {
      toast.show(errText(e));
    }
  };

  const remove = (w: DictEntry) =>
    undo.defer(`Removed “${w.phrase}”`, {
      hide: () => setHidden((h) => new Set(h).add(w.phrase)),
      restore: () =>
        setHidden((h) => {
          const next = new Set(h);
          next.delete(w.phrase);
          return next;
        }),
      commit: async () => {
        try {
          const r = await api.dictionary.remove({ phrase: w.phrase });
          if (r.note) toast.show(r.note);
          put((entries) => entries.filter((e) => e.phrase !== w.phrase));
        } catch (e) {
          toast.show(errText(e));
        } finally {
          setHidden((h) => {
            const next = new Set(h);
            next.delete(w.phrase);
            return next;
          });
        }
      },
    });

  return (
    <>
      <h1>Dictionary</h1>
      <p className="lede">Names, jargon and product terms you want recognized correctly.</p>
      <div className={styles.adder}>
        <label className={styles.field}>
          <input
            ref={adder}
            placeholder="Add a word or phrase, e.g. Kubernetes"
            aria-label="New word or phrase"
            onKeyDown={(e: KeyboardEvent<HTMLInputElement>) => {
              if (e.key === "Enter") void add();
            }}
          />
        </label>
        <button type="button" className={`${styles.btn} ${styles.primary}`} onClick={() => void add()}>
          Add
        </button>
      </div>
      {model && <ModelNote model={model} />}
      {shown.length ? (
        <>
          <div className={styles.listHead}>
            <h2 className={styles.group}>
              {shown.length}
              {shown.length === 1 ? " word" : " words"}
            </h2>
            <span className={`${styles.hint} ${styles.faint}`} style={{ fontSize: 12 }}>
              Recognition strength
            </span>
          </div>
          <div className={styles.card}>
            {shown.map((w) => (
              <WordRow key={w.phrase} entry={w} onRename={rename} onStrength={setStrength} onRemove={remove} />
            ))}
          </div>
          <p className={styles.footnote}>
            <b>Normal</b> works for most words. Raise it only if a word is still missed: the stronger it is, the
            more likely it appears when you didn't say it.
          </p>
        </>
      ) : (
        <Empty title="Your dictionary is empty" detail="Add names and terms the speech model gets wrong." />
      )}
    </>
  );
}

function Empty({ title, detail }: { title: string; detail: string }) {
  return (
    <div className={styles.empty}>
      <strong>{title}</strong>
      {detail}
    </div>
  );
}

/** Whether the words are used: the hint under the adder. */
function ModelNote({ model }: { model: SpeechModel }) {
  return (
    <div className={`${styles.note} ${model.streaming ? styles.sage : styles.apr}`}>
      <Icon name={model.streaming ? "check" : "info"} size={16} />
      <span>
        {model.streaming
          ? `Your speech model, ${model.name}, uses these words.`
          : `Your speech model, ${model.name}, ignores the dictionary. Models with live text use it; switch in Settings › Models.`}
      </span>
    </div>
  );
}

function WordRow({
  entry,
  onRename,
  onStrength,
  onRemove,
}: {
  entry: DictEntry;
  onRename: (entry: DictEntry, phrase: string) => Promise<void>;
  onStrength: (entry: DictEntry, strength: Strength) => Promise<void>;
  onRemove: (entry: DictEntry) => void;
}) {
  const [editing, setEditing] = useState(false);
  return (
    <div className={styles.word}>
      {editing ? (
        <PhraseEditor
          entry={entry}
          onCommit={async (phrase) => {
            setEditing(false);
            await onRename(entry, phrase);
          }}
          onCancel={() => setEditing(false)}
        />
      ) : (
        <span
          role="button"
          tabIndex={0}
          aria-label={"Edit " + entry.phrase}
          onClick={() => setEditing(true)}
          onKeyDown={(e) => {
            if (e.key === "Enter" || e.key === " ") {
              e.preventDefault();
              setEditing(true);
            }
          }}
        >
          {entry.phrase}
        </span>
      )}
      <div className={`${styles.seg} ${styles.sm}`} role="group" aria-label={"Recognition strength for " + entry.phrase}>
        {STRENGTHS.map(([value, label]) => (
          <button
            key={value}
            type="button"
            aria-pressed={strengthOf(entry.boost) === value}
            onClick={() => void onStrength(entry, value)}
          >
            {label}
          </button>
        ))}
      </div>
      <button type="button" className={styles.ghost} aria-label={"Remove " + entry.phrase} onClick={() => onRemove(entry)}>
        <Icon name="x" />
      </button>
    </div>
  );
}

/** The phrase turned into an input; Enter or blur saves, Escape cancels. */
function PhraseEditor({
  entry,
  onCommit,
  onCancel,
}: {
  entry: DictEntry;
  onCommit: (phrase: string) => Promise<void>;
  onCancel: () => void;
}) {
  const input = useRef<HTMLInputElement>(null);
  const done = useRef(false);
  const save = () => {
    if (done.current) return;
    done.current = true;
    void onCommit(input.current?.value ?? entry.phrase);
  };
  return (
    <input
      ref={input}
      className={styles.edit}
      defaultValue={entry.phrase}
      aria-label={"Edit " + entry.phrase}
      autoFocus
      onKeyDown={(e) => {
        if (e.key === "Enter") save();
        else if (e.key === "Escape") {
          done.current = true;
          onCancel();
        }
      }}
      onBlur={save}
    />
  );
}
