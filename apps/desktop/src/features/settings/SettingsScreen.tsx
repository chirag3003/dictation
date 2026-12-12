import type { SettingsSection } from "../../app/navigation";

/** Placeholder; the real screen is built in a later ticket. */
export function SettingsScreen({ section }: { section: SettingsSection }) {
  return (
    <>
      <h1>Settings</h1>
      <p className="lede" data-section={section} />
    </>
  );
}
