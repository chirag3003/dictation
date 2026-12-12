/**
 * The typed Hub API. Components only ever see `HubApi`; they never call
 * Tauri, `fetch` or a mock directly.
 *
 * `createHubApi(transport)` turns a dumb `HubTransport` (send a method name
 * and params, get JSON back, receive pushed events) into the typed,
 * validated API. Validation lives here, once, so every adapter gets it:
 * params are checked before they leave, results and events as they arrive.
 */
import { z } from "zod";
import {
  type Contract,
  type MethodName,
  type HubEventType,
  type HubEvent,
  contract,
  HubEvent as HubEventSchema,
} from "./contract";

export type HubErrorCode =
  /** The Hub's own helper (sidecar) isn't running or crashed. */
  | "bridge-unavailable"
  /** Dictation's background service isn't running. */
  | "service-down"
  /** Hub and engine speak different API versions. */
  | "incompatible"
  /** A response didn't match its schema: a contract bug, not a user error. */
  | "invalid-response"
  /** The UI sent parameters that don't match the schema. */
  | "invalid-request"
  /** The engine reported an error; the message is user-presentable. */
  | "engine";

export class HubError extends Error {
  readonly code: HubErrorCode;
  constructor(code: HubErrorCode, message: string, options?: ErrorOptions) {
    super(message, options);
    this.name = "HubError";
    this.code = code;
  }
}

/** What an adapter provides. Everything else is shared. */
export interface HubTransport {
  /** Send `method` with `params` and resolve with the raw result. Reject with a HubError. */
  call(method: MethodName, params: unknown): Promise<unknown>;
  /** Receive raw pushed events. Returns an unsubscribe function. */
  subscribe(handler: (raw: unknown) => void): () => void;
}

// ---- Types derived from the contract ---------------------------------------

type Names = MethodName;
type NamespaceOf<N extends string> = N extends `${infer NS}.${string}` ? NS : never;
type MemberOf<N extends string> = N extends `${string}.${infer M}` ? M : never;
type Namespace = NamespaceOf<Names>;

type Method<K extends Names> = [z.input<Contract[K]["params"]>] extends [void]
  ? () => Promise<z.output<Contract[K]["result"]>>
  : (params: z.input<Contract[K]["params"]>) => Promise<z.output<Contract[K]["result"]>>;

export interface HubEvents {
  /** Subscribe to one event type. Returns an unsubscribe function. */
  on<T extends HubEventType>(
    type: T,
    handler: (event: Extract<HubEvent, { type: T }>) => void,
  ): () => void;
}

export type HubApi = {
  [NS in Namespace]: { [K in Names as NamespaceOf<K> extends NS ? MemberOf<K> : never]: Method<K> };
} & { events: HubEvents };

// ---- Implementation --------------------------------------------------------

export function createHubApi(transport: HubTransport): HubApi {
  const api: Record<string, Record<string, unknown>> = {};

  for (const name of Object.keys(contract) as Names[]) {
    const [ns, member] = name.split(".") as [string, string];
    const spec = contract[name];
    (api[ns] ??= {})[member] = async (params?: unknown) => {
      const sent = spec.params.safeParse(params);
      if (!sent.success) {
        throw new HubError("invalid-request", `${name}: ${z.prettifyError(sent.error)}`);
      }
      const raw = await transport.call(name, sent.data);
      const got = spec.result.safeParse(raw);
      if (!got.success) {
        throw new HubError("invalid-response", `${name}: ${z.prettifyError(got.error)}`);
      }
      return got.data;
    };
  }

  const events: HubEvents = {
    on(type, handler) {
      return transport.subscribe((raw) => {
        const parsed = HubEventSchema.safeParse(raw);
        if (!parsed.success) {
          console.warn("Dropped invalid Hub event", z.prettifyError(parsed.error));
          return;
        }
        if (parsed.data.type === type) handler(parsed.data as never);
      });
    },
  };

  return { ...api, events } as unknown as HubApi;
}
