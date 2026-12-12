/** Sizes as the current Hub words them (js/ui.js `mb` and `gib`). */
export const mb = (n: number) =>
  n >= 1e9 ? `${(n / 1e9).toFixed(2)} GB` : `${(n / 1e6).toFixed(n < 1e7 ? 1 : 0)} MB`;

export const gib = (n: number) => `~${(n / (1 << 30)).toFixed(1)} GB`;

/** "Parakeet TDT 0.6B (int8)" → ["Parakeet TDT 0.6B", "int8"]. */
export function splitName(name: string): [string, string] {
  const i = name.indexOf(" (");
  return i < 0 ? [name, ""] : [name.slice(0, i), name.slice(i + 2, -1)];
}

export const capitalize = (s: string) => (s ? s[0]!.toUpperCase() + s.slice(1) : s);
