# Hub API

The UI talks to one typed API, `HubApi`, and never to Tauri or a mock directly.

```
React (features/, shell/)  →  hooks in hub/react.tsx  →  HubApi  →  transport
                                                          │            ├─ adapters/mock    (dev only, in-memory)
                                                          │            └─ adapters/tauri   (hub_call → Go sidecar)
                                                  validated by Zod schemas in contract.ts
```

| File | Role |
| --- | --- |
| `contract.ts` | Single source of truth: Zod schemas, the `contract` method table, events, `HUB_API_VERSION`. Types are inferred. |
| `api.ts` | `HubApi` type (derived from the contract), `HubError`, and `createHubApi(transport)`, which validates params, results and events for **every** adapter. |
| `adapters/mock/` | Interactive mock: `scenarios.ts` (what the engine looks like), `fixtures.ts`, `index.ts` (handlers + `MockController`). |
| `adapters/tauri.ts` | The real transport: one allow-listed `hub_call(method, params)` command to the Rust side (which fronts the Go sidecar), and `hub-event` for pushed events. |
| `select.ts` | Picks the adapter at build time. The mock is reachable only when `import.meta.env.DEV` and `VITE_HUB_ADAPTER=mock`, so production bundles contain no mock code or fixtures. |
| `connection.ts` | `deriveConnection`: the one place that decides the connection state (`connected`, `service-down`, `loading`, `bridge-unavailable`, `incompatible`). |
| `react.tsx` | `HubProvider`, query hooks (`useSummary`, `useHistory`, `useCapabilities`, `useConnection`), and the bridge from engine events to query invalidation. |

## Adding a method

1. In `contract.ts`, add the schemas and an entry to `contract`, keyed `namespace.method`:
   `"dictionary.list": method(z.void(), z.array(DictEntry))`. `api.dictionary.list()` is then typed automatically.
2. Add a handler with the same key in `adapters/mock/index.ts` (the `handlers` table; the compiler forces it). Return raw data; it is validated for you. Add fixtures and scenario switches as needed.
3. Add a hook in `react.tsx` if screens need it as a query, and test through the API with Vitest (`createMockAdapter(scenario)`).
4. The Go sidecar: register the method in `packages/engine/internal/bridge/methods.go` (three lines; the registry forces the golden contract and the e2e smoke test to pick it up) and add its name to the Rust allow list (`src-tauri/src/bridge.rs`). `go test ./internal/bridge -update` writes its golden JSON, which `contract.golden.test.ts` parses here with the same schemas.

Capabilities decide what the UI shows (`useCapabilities()`); never check the OS name.

## Running

- `moon run desktop:dev-web`: browser on the mock, with a scenario/theme panel bottom-left.
- `moon run desktop:dev`: Tauri window on the mock.
- `moon run desktop:dev-native`: Tauri window on the real Go sidecar (`engine:bridge` builds and stages it; issue says `desktop:dev:native`, moon task ids can't contain `:`).
- `moon run desktop:test`, `moon run desktop:typecheck`.
