/**
 * Settings: the sub-page tabs and the pages. General, History & privacy
 * and Advanced (issue #46), Models (#47), and Writing and Providers (#48).
 */
import { SETTINGS_SECTIONS, useNavigation, type SettingsSection } from "../../app/navigation";
import { useHub, useSettings } from "../../hub/react";
import type { SettingsValues } from "../../hub/contract";
import { useToast } from "../../components/ui/Toast";
import { useQueryClient } from "@tanstack/react-query";
import { AdvancedPage } from "./AdvancedPage";
import { Empty, errText } from "./controls";
import { GeneralPage } from "./GeneralPage";
import { HistoryPage } from "./HistoryPage";
import { ModelsPage } from "./models/ModelsPage";
import { ProvidersPanel, WritingPanel } from "./providers";
import styles from "./Settings.module.css";

function Page({ section }: { section: SettingsSection }) {
  const settings = useSettings();
  if (settings.isError) {
    return <Empty title="Couldn't load settings" detail={String((settings.error as Error).message)} />;
  }
  if (!settings.data) return null;
  switch (section) {
    case "general":
      return <GeneralPage values={settings.data} />;
    case "history":
      return <HistoryPage values={settings.data} />;
    case "advanced":
      return <AdvancedPage values={settings.data} />;
    case "models":
      return <ModelsPage />;
    case "providers":
      return <ProvidersPanel />;
    case "writing":
      return <Writing values={settings.data} />;
    default:
      return <p className="lede" data-section={section} />;
  }
}

/** Settings › Writing: the Cleanup mode and the Local/Cloud stage, plus
 *  the settings that live with them. */
function Writing({ values }: { values: SettingsValues }) {
  const api = useHub();
  const toast = useToast();
  const qc = useQueryClient();
  return (
    <WritingPanel
      cleanupLLM={values.cleanupLLM}
      cleanupStatus={values.cleanupStatus}
      onPickCleanup={async (smart) => {
        try {
          await api.settings.set({ key: "cleanup_llm", value: String(smart) });
          await qc.invalidateQueries();
        } catch (e) {
          toast.show(errText(e));
        }
      }}
    />
  );
}

export function SettingsScreen({ section }: { section: SettingsSection }) {
  const { navigate } = useNavigation();
  return (
    <div className={styles.page}>
      <h1>Settings</h1>
      <div className={styles.tabs} role="tablist">
        {SETTINGS_SECTIONS.map(([id, label]) => (
          <button
            key={id}
            type="button"
            role="tab"
            aria-selected={id === section}
            onClick={() => navigate({ name: "settings", section: id })}
          >
            {label}
          </button>
        ))}
      </div>
      <Page section={section} />
    </div>
  );
}
