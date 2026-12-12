/**
 * The contract check (ADR 0008): the Go sidecar's golden JSON files, one
 * per implemented method, written by `go test ./internal/bridge` into
 * packages/engine's shared test data. Every file must parse with the same
 * Zod schemas the UI validates with, and the two method tables must match
 * exactly, so a method added or changed on either side fails here.
 */
import { describe, expect, it } from "vitest";
import { contract, type MethodName } from "./contract";

interface Golden {
  method: string;
  readOnly: boolean;
  params: unknown;
  result: unknown;
}

const goldenFiles = import.meta.glob<Golden>(
  "../../../../packages/engine/internal/bridge/testdata/contract/*.json",
  { eager: true, import: "default" },
);
const goldens = Object.values(goldenFiles);

describe("golden contract files", () => {
  it("cover the contract exactly", () => {
    expect(goldens.map((g) => g.method).sort()).toEqual(Object.keys(contract).sort());
    expect(goldens.every((g) => typeof g.readOnly === "boolean")).toBe(true);
  });

  it.each(goldens.map((g) => [g.method, g] as const))(
    "%s parses with its Zod schemas",
    (_method, golden) => {
      const spec = contract[golden.method as MethodName];
      // No params is `undefined` on the wire: the goldens record it as null.
      expect(spec.params.safeParse(golden.params ?? undefined).success).toBe(true);
      expect(spec.result.safeParse(golden.result).success).toBe(true);
    },
  );
});
