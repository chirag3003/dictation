/**
 * Providers: services the user set up, with their own key, to run Cloud
 * models. Keys go to the engine once, for the keyring, and never come back.
 * Ported from the current Hub's providers.js: same copy, same behaviour.
 *
 * `ProvidersPanel` is the Settings › Providers page; `AddProviderForm` is
 * the add form on its own, which first-run Setup embeds.
 */
import { useEffect, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useHub } from "../../../hub/react";
import type { KeyResult, ProviderInfo, ProvidersPage } from "../../../hub/contract";
import { defaultProviderName, providerFormError } from "../../../lib/hub-logic/logic";
import { Icon } from "../../../components/ui/Icon";
import { useConfirm } from "../../../components/ui/Dialog";
import { useToast } from "../../../components/ui/Toast";
import { errText, useProvidersPage } from "./hooks";
import styles from "./Providers.module.css";

export function ProvidersPanel() {
  const page = useProvidersPage();
  const [result, setResult] = useState<KeyResult | null>(null);

  if (page.isError) return <Empty title="Couldn't load your Providers" detail={errText(page.error)} />;
  if (!page.data) return null;
  const { providers } = page.data;

  return (
    <>
      <p className="lede">
        Services that can run the speech or cleanup model in the cloud, with your own key. Keys are kept in your
        desktop keyring, never in the settings file. Nothing is sent anywhere until you choose a Provider for a model.
      </p>
      <div>{result && <KeyNote result={result} />}</div>
      {providers.length ? (
        <div className={styles.card}>
          {providers.map((p) => (
            <ProviderRow key={p.id} provider={p} onResult={setResult} />
          ))}
        </div>
      ) : (
        <Empty title="No Providers yet" detail="Dictation runs fully offline. Add a Provider below to use cloud models." />
      )}
      <h2 className={styles.group} style={{ marginTop: 24 }}>
        Add a Provider
      </h2>
      <AddProviderForm page={page.data} />
    </>
  );
}

function KeyNote({ result }: { result: KeyResult }) {
  return result.warning ? (
    <div className={`${styles.note} ${styles.apr}`}>
      <Icon name="info" size={16} />
      <span>{result.warning}</span>
    </div>
  ) : (
    <div className={`${styles.note} ${styles.sage}`}>
      <Icon name="check" size={16} />
      <span>{result.note || "Saved"}</span>
    </div>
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

function ProviderRow({ provider: p, onResult }: { provider: ProviderInfo; onResult(r: KeyResult): void }) {
  const api = useHub();
  const qc = useQueryClient();
  const toast = useToast();
  const confirm = useConfirm();
  const [busy, setBusy] = useState(false);
  const [replacing, setReplacing] = useState(false);
  const [key, setKey] = useState("");

  const test = async () => {
    setBusy(true);
    try {
      onResult(await api.providers.test({ id: p.id }));
    } catch (e) {
      toast.show(errText(e));
    } finally {
      setBusy(false);
    }
  };
  const saveKey = async () => {
    try {
      onResult(await api.providers.replaceKey({ id: p.id, key }));
      setKey("");
      setReplacing(false);
    } catch (e) {
      toast.show(errText(e));
    }
  };
  const remove = async () => {
    if (!(await confirm({ title: `Remove ${p.name}?`, body: "Its key is deleted from your keyring.", okLabel: "Remove", danger: true }))) return;
    try {
      await api.providers.remove({ id: p.id });
      toast.show(`Removed ${p.name}`);
      await qc.invalidateQueries({ queryKey: ["providers"] });
    } catch (e) {
      toast.show(errText(e));
    }
  };

  return (
    <div className={styles.row}>
      <div className={styles.label}>
        <div>{p.name}</div>
        <div className={styles.hint}>{p.presetName + (p.preset === "custom" ? ` · ${p.baseUrl}` : "")}</div>
      </div>
      <div className={styles.acts}>
        <button type="button" className={`${styles.btn} ${styles.sm}`} disabled={busy} onClick={() => void test()}>
          Test
        </button>
        <button type="button" className={`${styles.btn} ${styles.sm}`} onClick={() => setReplacing((r) => !r)}>
          Replace key
        </button>
        <button type="button" className={styles.ghost} aria-label={`Remove ${p.name}`} onClick={() => void remove()}>
          <Icon name="trash" />
        </button>
      </div>
      {replacing && (
        <div className={styles.replace}>
          <div className={styles.adder}>
            <label className={styles.field}>
              <input
                type="password"
                placeholder="New key"
                aria-label={`New key for ${p.name}`}
                autoComplete="off"
                autoFocus
                value={key}
                onChange={(e) => setKey(e.target.value)}
              />
            </label>
            <button type="button" className={`${styles.btn} ${styles.primary}`} onClick={() => void saveKey()}>
              Save key
            </button>
          </div>
        </div>
      )}
    </div>
  );
}

/**
 * The add-a-Provider form. Without `page` it loads the presets itself
 * (Setup embeds it that way); `onAdded` runs after a Provider is saved.
 */
export function AddProviderForm({ page, onAdded }: { page?: ProvidersPage; onAdded?: (r: KeyResult) => void }) {
  const own = useProvidersPage();
  const data = page ?? own.data;
  if (!data) return null;
  return <Form page={data} onAdded={onAdded} />;
}

function Form({ page, onAdded }: { page: ProvidersPage; onAdded?: (r: KeyResult) => void }) {
  const api = useHub();
  const qc = useQueryClient();
  const toast = useToast();
  const [presetId, setPresetId] = useState(page.presets[0]?.id ?? "");
  const preset = page.presets.find((p) => p.id === presetId) ?? page.presets[0];
  const [name, setName] = useState(() => (preset ? defaultProviderName(preset, page.providers) : ""));
  const [url, setUrl] = useState("");
  const [key, setKey] = useState("");
  const [busy, setBusy] = useState(false);

  // A Provider added elsewhere may take the suggested name.
  useEffect(() => {
    if (preset) setName((n) => (n === "" ? defaultProviderName(preset, page.providers) : n));
  }, [preset, page.providers]);

  if (!preset) return null;

  const choose = (id: string) => {
    setPresetId(id);
    const next = page.presets.find((p) => p.id === id);
    if (next) setName(defaultProviderName(next, page.providers));
  };

  const recommend = preset.needsUrl
    ? "Any service that speaks the OpenAI API, including Ollama or LM Studio on this computer."
    : preset.speech || preset.cleanup
      ? `Recommended models: ${[preset.speech, preset.cleanup].filter(Boolean).join(" for speech, ")} for cleanup.`
      : `You'll pick models from ${preset.name}'s list.`;

  const add = async () => {
    const bad = providerFormError(preset, { name, key, url });
    if (bad) {
      toast.show(bad);
      return;
    }
    setBusy(true);
    try {
      // The key is sent once, here, and cleared from the form.
      const r = await api.providers.add({
        preset: preset.id,
        name: name.trim(),
        baseUrl: preset.needsUrl ? url.trim() : "",
        key,
      });
      setKey("");
      toast.show(`Added ${name.trim()}`);
      await qc.invalidateQueries({ queryKey: ["providers"] });
      onAdded?.(r);
    } catch (e) {
      toast.show(errText(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className={`${styles.card} ${styles.addCard}`}>
      <div className={styles.addTop}>
        <select className={styles.select} aria-label="Provider preset" value={preset.id} onChange={(e) => choose(e.target.value)}>
          {page.presets.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </select>
        <label className={styles.field}>
          <input placeholder="Name" aria-label="Provider name" value={name} onChange={(e) => setName(e.target.value)} />
        </label>
      </div>
      <div className={styles.addRest}>
        {preset.needsUrl && (
          <label className={styles.field}>
            <input
              placeholder="Base URL, e.g. http://localhost:11434/v1"
              aria-label="Base URL"
              value={url}
              onChange={(e) => setUrl(e.target.value)}
            />
          </label>
        )}
        <div className={styles.adder}>
          <label className={styles.field}>
            <input
              type="password"
              placeholder="Key"
              aria-label="Key"
              autoComplete="off"
              value={key}
              onChange={(e) => setKey(e.target.value)}
            />
          </label>
          <button type="button" className={`${styles.btn} ${styles.primary}`} disabled={busy} onClick={() => void add()}>
            Add
          </button>
        </div>
      </div>
      <p className={`${styles.hint} ${styles.recommend}`}>{recommend}</p>
    </div>
  );
}
