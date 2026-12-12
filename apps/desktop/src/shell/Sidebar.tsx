import type { ReactNode } from "react";
import { useNavigation, type Route } from "../app/navigation";
import { useCapabilities } from "../hub/react";
import { windowChrome } from "./chrome";
import { StatusCard } from "./StatusCard";
import styles from "./Sidebar.module.css";

const svg = { viewBox: "0 0 24 24", fill: "none", stroke: "currentColor", strokeWidth: 1.7, strokeLinecap: "round", strokeLinejoin: "round", "aria-hidden": true } as const;

interface Item {
  label: string;
  route: Route;
  icon: ReactNode;
}

const home: Item = { label: "Home", route: { name: "home" }, icon: <svg {...svg}><path d="M3 10.5L12 3l9 7.5" /><path d="M5 9.5V20h14V9.5" /></svg> };
const dictionary: Item = { label: "Dictionary", route: { name: "dictionary" }, icon: <svg {...svg}><path d="M5 4h11a3 3 0 0 1 3 3v13H8a3 3 0 0 1-3-3z" /><path d="M5 17a3 3 0 0 1 3-3h11" /></svg> };
const styleItem: Item = { label: "Styles", route: { name: "styles" }, icon: <svg {...svg}><path d="M4 7V5h16v2" /><path d="M12 5v14" /><path d="M9 19h6" /></svg> };
const settings: Item = { label: "Settings", route: { name: "settings", section: "general" }, icon: <svg {...svg}><path d="M4 7h10M18 7h2M4 17h4M12 17h8" /><circle cx="16" cy="7" r="2" /><circle cx="10" cy="17" r="2" /></svg> };

export function Sidebar() {
  const chrome = windowChrome(useCapabilities());
  const { route, navigate } = useNavigation();
  const item = (it: Item) => (
    <button
      key={it.label}
      type="button"
      className={styles.nav}
      aria-current={route.name === it.route.name ? "page" : undefined}
      onClick={() => navigate(it.route)}
    >
      {it.icon}
      {it.label}
    </button>
  );
  return (
    <nav className={styles.side} aria-label="Main" data-window-chrome={chrome} data-tauri-drag-region>
      <div className={styles.brand}>
        <div className={styles.mark} aria-hidden="true">
          {[5, 10, 7, 11, 4].map((h, i) => (
            <i key={i} style={{ height: h }} />
          ))}
        </div>
        Dictation
      </div>
      {item(home)}
      {item(dictionary)}
      {item(styleItem)}
      <div className={styles.spacer} />
      <StatusCard />
      {item(settings)}
    </nav>
  );
}
