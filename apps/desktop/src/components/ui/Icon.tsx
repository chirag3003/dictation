/** SVG icons ported from the current Hub. Path data is `|`-separated. */
const ICONS = {
  copy: "M9 9h11v11H9z|M16 9V5a1 1 0 0 0-1-1H5a1 1 0 0 0-1 1v10a1 1 0 0 0 1 1h4",
  insert: "M20 5v7a3 3 0 0 1-3 3H5|M9 11l-4 4 4 4",
  trash: "M4 7h16|M10 11v6|M14 11v6|M6 7l1 13h10l1-13|M9 7V4h6v3",
  x: "M6 6l12 12|M18 6L6 18",
  search: "M16 16l4 4|M11 4.5a6.5 6.5 0 1 1 0 13a6.5 6.5 0 0 1 0-13",
  check: "M5 12l4 4 10-10",
  lock: "M5 11h14v9H5z|M8 11V8a4 4 0 0 1 8 0v3",
  info: "M12 8h.01|M12 11v5|M12 3a9 9 0 1 1 0 18a9 9 0 0 1 0-18",
  grip: "M9 6h.01|M15 6h.01|M9 12h.01|M15 12h.01|M9 18h.01|M15 18h.01",
} as const;

export type IconName = keyof typeof ICONS;

export function Icon({ name, size = 14 }: { name: IconName; size?: number }) {
  return (
    <svg
      viewBox="0 0 24 24"
      width={size}
      height={size}
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      {ICONS[name].split("|").map((d) => (
        <path key={d} d={d} />
      ))}
    </svg>
  );
}
