/**
 * The visual parity check for the new Hub.
 *
 *   pnpm parity          (or: moon run desktop:parity)
 *
 * It serves the current Hub's frontend unmodified behind a shim for the
 * Wails runtime, serves the new Hub on its mock adapter, screenshots both in
 * Playwright's WebKit (the closest match to the WebKitGTK the current Hub
 * runs in) for every scenario in `scenarios.ts`, and pixel-diffs each pair
 * with a small tolerance.
 *
 * Output lands in `.artifacts/`: `<scenario>/{legacy,next,diff}.png` and a
 * `report.html` showing both images and the diff for every scenario. The
 * command exits non-zero when any scenario differs.
 *
 * System requirements: the Playwright WebKit browser and its libraries
 * (`npx playwright install webkit` and `sudo npx playwright install-deps
 * webkit`). Everything else is local; the app makes no network calls.
 */
import { mkdir, rm, writeFile } from "node:fs/promises";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import pixelmatch from "pixelmatch";
import { PNG } from "pngjs";
import { webkit, type BrowserContext, type Page } from "playwright";
import { build } from "vite";
import { DIFF, FIXED_NOW, SURFACE, VIEWPORT, type Theme } from "./constants.ts";
import { scenarios, scenarioId, type ParityScenario } from "./scenarios.ts";
import { screen, type HubName, type Screen } from "./screens.ts";
import { startServer, type Server } from "./serve.ts";

const here = dirname(fileURLToPath(import.meta.url));
const artifacts = join(here, ".artifacts");
const legacyRoot = join(here, "..", "..", "..", "packages", "engine", "cmd", "dictation-hub", "frontend");

/** Freezes a page's clock at `fixed`, before any of its scripts run, so
 *  both Hubs see the same "now" (see FIXED_NOW). */
function freezeClock(fixed: number) {
  const RealDate = Date;
  const Frozen = function (...args: unknown[]): Date {
    return args.length ? new RealDate(...(args as [number])) : new RealDate(fixed);
  } as unknown as DateConstructor;
  Frozen.now = () => fixed;
  Frozen.parse = RealDate.parse;
  Frozen.UTC = RealDate.UTC;
  (Frozen as unknown as { prototype: unknown }).prototype = RealDate.prototype;
  (globalThis as { Date: DateConstructor }).Date = Frozen;
}

interface Result {
  scenario: ParityScenario;
  id: string;
  ok: boolean;
  note: string;
}

/** Open one Hub at a scenario and wait until the shell has settled. */
async function open(context: BrowserContext, origin: string, hub: HubName, scenario: ParityScenario) {
  const path = hub === "legacy" ? "/index.html" : "/next/index.html";
  const page = await context.newPage();
  await page.goto(`${origin}${path}?scenario=${scenario.mock}`, { waitUntil: "load" });
  await page.evaluate(() => document.fonts.ready.then(() => undefined));
  await page.waitForFunction(() => (document.querySelector("main")?.childElementCount ?? 0) > 0);
  // The status card settles last: it waits for the summary and history.
  if (hub === "legacy") {
    await page.waitForFunction(() => document.querySelector("#status b")?.textContent !== "Checking…");
  } else {
    await page.waitForFunction(
      () => document.querySelector("[data-connection]")?.getAttribute("data-connection") !== "checking",
    );
  }
  await page.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(() => r(null)))));
  return page;
}

/** Screenshot what the screen registry says this scenario captures. */
async function capture(page: Page, hub: HubName, scr: Screen, theme: Theme): Promise<Buffer> {
  const { target, mask, isolate } = scr.capture[hub];
  if (isolate) {
    // Keeps the layout, shows the plain surface behind overlay widgets.
    await page.evaluate(() => {
      const main = document.querySelector("main");
      if (main) main.style.visibility = "hidden";
    });
  }
  const options = {
    animations: "disabled" as const,
    caret: "hide" as const,
    ...(mask ? { mask: [page.locator(mask)], maskColor: SURFACE[theme] } : {}),
  };
  return target ? await page.locator(target).screenshot(options) : await page.screenshot(options);
}

function diff(legacy: Buffer, next: Buffer): { ok: boolean; note: string; png: Buffer | null } {
  const a = PNG.sync.read(legacy);
  const b = PNG.sync.read(next);
  if (a.width !== b.width || a.height !== b.height) {
    return {
      ok: false,
      note: `sizes differ: ${a.width}×${a.height} (current) vs ${b.width}×${b.height} (new)`,
      png: null,
    };
  }
  const out = new PNG({ width: a.width, height: a.height });
  const pixels = pixelmatch(a.data, b.data, out.data, a.width, a.height, { threshold: DIFF.threshold });
  const total = a.width * a.height;
  const ok = pixels <= Math.round(total * DIFF.maxDiffPixelRatio);
  return {
    ok,
    note: ok ? `${pixels} differing pixels` : `${pixels} differing pixels (${((pixels / total) * 100).toFixed(2)}%)`,
    png: PNG.sync.write(out),
  };
}

function report(results: Result[]): string {
  const rows = results
    .map(({ scenario, id, ok, note }) => {
      const cells = ["legacy", "next", "diff"]
        .map((name) => `<figure><img src="${id}/${name}.png" alt="${name}"><figcaption>${name}</figcaption></figure>`)
        .join("\n");
      return `<section>
<h2 id="${id}">${ok ? "✓" : "✗"} ${id}</h2>
<p>${scenario.screen} · ${scenario.theme} · mock “${scenario.mock}” — ${note}</p>
<div class="shots">${cells}</div>
</section>`;
    })
    .join("\n");
  return `<!doctype html>
<meta charset="utf-8">
<title>Hub visual parity</title>
<style>
  body { font: 14px/1.5 system-ui, sans-serif; margin: 24px; background: #fbfbfc; color: #18181b; }
  section { margin: 0 0 32px; }
  h2 { font-size: 16px; margin: 0 0 4px; }
  .shots { display: flex; gap: 16px; align-items: flex-start; }
  figure { margin: 0; }
  img { max-width: 32vw; border: 1px solid #d4d4d8; background: #fff; image-rendering: pixelated; }
  figcaption { font-size: 12px; color: #71717a; margin-top: 4px; }
</style>
<h1>Hub visual parity — ${results.filter((r) => r.ok).length}/${results.length} scenarios match</h1>
<p>Left: the current Hub. Middle: the new Hub. Right: differing pixels.</p>
${rows}`;
}

async function main() {
  await rm(artifacts, { recursive: true, force: true });
  await mkdir(artifacts, { recursive: true });

  console.log("Building the harness bundles…");
  await build({ configFile: join(here, "vite.hub.config.ts"), logLevel: "warn" });
  await build({ configFile: join(here, "vite.shim.config.ts"), logLevel: "warn" });

  let server: Server | null = null;
  const results: Result[] = [];
  try {
    server = await startServer({
      legacyRoot,
      nextRoot: join(artifacts, "next"),
      shimFile: join(artifacts, "shim", "wails-runtime.js"),
    });

    const browser = await webkit.launch({ headless: true });
    try {
      for (const scenario of scenarios) {
        const id = scenarioId(scenario);
        const scr = screen(scenario.screen);
        const shots: Partial<Record<HubName, Buffer>> = {};
        for (const hub of ["legacy", "next"] as const) {
          const context = await browser.newContext({
            viewport: VIEWPORT,
            deviceScaleFactor: 1,
            colorScheme: scenario.theme,
            reducedMotion: "reduce",
          });
          await context.addInitScript((theme: string) => localStorage.setItem("theme", theme), scenario.theme);
          await context.addInitScript(freezeClock, FIXED_NOW);
          const page = await open(context, server.origin, hub, scenario);
          await scr.prepare[hub](page);
          shots[hub] = await capture(page, hub, scr, scenario.theme);
          await context.close();
        }

        const dir = join(artifacts, id);
        await mkdir(dir, { recursive: true });
        await writeFile(join(dir, "legacy.png"), shots.legacy!);
        await writeFile(join(dir, "next.png"), shots.next!);
        const verdict = diff(shots.legacy!, shots.next!);
        if (verdict.png) await writeFile(join(dir, "diff.png"), verdict.png);
        results.push({ scenario, id, ok: verdict.ok, note: verdict.note });
        console.log(`  ${verdict.ok ? "✓" : "✗"} ${id}${verdict.ok ? "" : ` — ${verdict.note}`}`);
      }
    } finally {
      await browser.close();
    }
  } finally {
    await server?.close();
  }

  await writeFile(join(artifacts, "report.html"), report(results));
  const failed = results.filter((r) => !r.ok);
  console.log(`${results.length} scenarios, ${results.length - failed.length} match, ${failed.length} differ.`);
  console.log(`Report: ${join(artifacts, "report.html")}`);
  if (failed.length) process.exitCode = 1;
}

await main();
