<<<<<<< HEAD
/**
 * Settings: the sub-page tabs and the pages. General, History & privacy
 * and Advanced live here (issue #46); Writing, Models and Providers are
 * placeholders until their own tickets.
 */
import { SETTINGS_SECTIONS, useNavigation, type SettingsSection } from "../../app/navigation";
import { useSettings } from "../../hub/react";
import { AdvancedPage } from "./AdvancedPage";
import { Empty } from "./controls";
import { GeneralPage } from "./GeneralPage";
import { HistoryPage } from "./HistoryPage";
import styles from "./Settings.module.css";

function Page({ section }: { section: SettingsSection }) {
  const settings = useSettings();
  switch (section) {
    case "general":
    case "history":
    case "advanced": {
      if (settings.isError) {
        return <Empty title="Couldn't load settings" detail={String((settings.error as Error).message)} />;
      }
      if (!settings.data) return null;
      const Body = { general: GeneralPage, history: HistoryPage, advanced: AdvancedPage }[section];
      return <Body values={settings.data} />;
    }
    default:
      // Writing, Models and Providers: built in their own tickets.
      return <p className="lede" data-section={section} />;
  }
}
=======
import type { SettingsSection } from "../../app/navigation";
import { ModelsPage } from "./models/ModelsPage";
>>>>>>> hub/47

export function SettingsScreen({ section }: { section: SettingsSection }) {
<<<<<<< HEAD
  const { navigate } = useNavigation();
=======
  if (section === "models") {
    return (
      <>
        <h1>Settings</h1>
        <ModelsPage />
      </>
    );
  }
>>>>>>> hub/47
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
