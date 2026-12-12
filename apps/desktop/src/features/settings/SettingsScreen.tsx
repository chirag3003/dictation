import type { SettingsSection } from "../../app/navigation";
import { ModelsPage } from "./models/ModelsPage";

/** Placeholder; the real screen is built in a later ticket. */
export function SettingsScreen({ section }: { section: SettingsSection }) {
  if (section === "models") {
    return (
      <>
        <h1>Settings</h1>
        <ModelsPage />
      </>
    );
  }
  return (
    <>
      <h1>Settings</h1>
      <p className="lede" data-section={section} />
    </>
  );
}
