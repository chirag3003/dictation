import { useNavigation, type Route } from "../app/navigation";
import { ToastHost } from "../components/ui/Toast";
import { HomeScreen } from "../features/home/HomeScreen";
import { DictionaryScreen } from "../features/dictionary/DictionaryScreen";
import { StylesScreen } from "../features/styles/StylesScreen";
import { SettingsScreen } from "../features/settings/SettingsScreen";
import { SetupScreen } from "../features/setup/SetupScreen";
import { Sidebar } from "./Sidebar";
import { TitleBar } from "./TitleBar";
import styles from "./Shell.module.css";

function Screen({ route }: { route: Route }) {
  switch (route.name) {
    case "home": return <HomeScreen />;
    case "dictionary": return <DictionaryScreen />;
    case "styles": return <StylesScreen />;
    case "settings": return <SettingsScreen section={route.section} />;
    case "setup": return <SetupScreen />;
  }
}

/** Sidebar + title bar + scrolling content. Setup is full width, no sidebar. */
export function Shell() {
  const { route } = useNavigation();
  return (
    <div className={styles.app}>
      {route.name !== "setup" && <Sidebar />}
      <div className={styles.content}>
        <TitleBar />
        {/* Remounting on route change resets scroll, as the old Hub did. */}
        <div className={styles.scroll} key={route.name}>
          <main className={styles.page}>
            <Screen route={route} />
          </main>
        </div>
        <ToastHost />
      </div>
    </div>
  );
}
