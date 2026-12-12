# The Hub has its own look on every platform

> Amended by ADR 0008: on macOS the Hub uses the native traffic-light window controls in an overlay title bar. Linux and Windows keep the Hub's own title-bar controls, and the rest of this ADR stands.

The Hub uses its own design system (neutral zinc surfaces matching the Overlay, one periwinkle accent, pastel status colours; Inter, Instrument Serif and JetBrains Mono, bundled) and a frameless window with its own title-bar controls. It does not follow GNOME's libadwaita look, nor any other platform's. The product is meant to ship on Windows and macOS later with the same Hub, and a native-styled settings window read as "just another extension" rather than a product.

## Considered options

- **libadwaita look on Linux.** It fits GNOME, but it ties the Hub's look to one desktop, and each later platform would need its own styling.
- **Per-platform window controls.** They are familiar, but they need three variants to design and test; one consistent title bar is simpler.

## Consequences

- The Hub ignores the desktop's accent colour and fonts; it follows only the system's light or dark preference (overridable in Settings).
- Fonts ship inside the binary (about 110 KB), since ADR 0001 rules out font CDNs.
- Window dragging, minimise, maximise and close are ours to get right on each platform.
