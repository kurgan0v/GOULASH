import createClient from 'openapi-fetch';

import type { components, paths } from './schema';

export type Search = components['schemas']['Search'];
export type Supplier = components['schemas']['Supplier'];
export type ShortlistItem = components['schemas']['ShortlistItem'];
export type ShortlistStatus = components['schemas']['ShortlistStatus'];
export type Saved = components['schemas']['Saved'];
export type ErrorCode = components['schemas']['Error']['error'];

/** The API of the service, typed from api/openapi.yaml. It lives on the same origin. */
export const api = createClient<paths>({
  baseUrl: `${globalThis.location.origin}/api`,
  credentials: 'same-origin',
  // Looked up at each call rather than once, so tests can replace the network.
  fetch: (request) => globalThis.fetch(request),
});

/** A failed call: the code the API answered with, or "network" when it did not answer. */
export class ApiError extends Error {
  readonly code: ErrorCode | 'network';
  /** Seconds until a rate-limited call may be repeated, when the API said. */
  readonly retryAfter: number | null;

  constructor(code: ErrorCode | 'network', retryAfter: number | null = null) {
    super(code);
    this.name = 'ApiError';
    this.code = code;
    this.retryAfter = retryAfter;
  }
}

interface Result<T> {
  data?: T;
  error?: unknown;
  response: Response;
}

/** Returns the data of a call or throws an ApiError with the code the API answered with. */
export async function unwrap<T>(call: Promise<Result<T>>): Promise<T> {
  let result: Result<T>;
  try {
    result = await call;
  } catch {
    throw new ApiError('network');
  }
  if (result.response.ok) {
    // A 204 has no body: its data is undefined, which is what its callers expect.
    return result.data as T;
  }
  const retry = Number(result.response.headers.get('Retry-After'));
  throw new ApiError(errorCode(result.error), Number.isFinite(retry) && retry > 0 ? retry : null);
}

const knownCodes: readonly ErrorCode[] = [
  'invalid_request',
  'invalid_category',
  'invalid_region',
  'invalid_status',
  'invalid_note',
  'too_large',
  'not_found',
  'cross_origin',
  'rate_limited',
  'daily_budget_exhausted',
  'internal',
];

function errorCode(body: unknown): ErrorCode {
  if (typeof body === 'object' && body !== null && 'error' in body) {
    const code = body.error;
    const known = knownCodes.find((c) => c === code);
    if (known) return known;
  }
  return 'internal';
}

type Schemas = components['schemas'];
export type Costs = Schemas['Costs'];

/** An entry of the journal of a search, its data typed by its kind. */
export type SearchEvent = Pick<Schemas['SearchEvent'], 'id' | 'at'> &
  (
    | { kind: 'stage'; data: Schemas['StageEvent'] }
    | { kind: 'plan'; data: Schemas['PlanEvent'] }
    | { kind: 'source'; data: Schemas['SourceEvent'] }
    | { kind: 'triage'; data: Schemas['TriageEvent'] }
    | { kind: 'merged'; data: Schemas['MergedEvent'] }
    | { kind: 'sites'; data: Schemas['SitesEvent'] }
    | { kind: 'candidate'; data: Schemas['CandidateEvent'] }
    | { kind: 'company'; data: Schemas['CompanyEvent'] }
    | { kind: 'registry'; data: Schemas['RegistryEvent'] }
    | { kind: 'done'; data: Schemas['DoneEvent'] }
    | { kind: 'failed'; data: Schemas['FailedEvent'] }
  );

const eventKinds: readonly string[] = [
  'stage',
  'plan',
  'source',
  'triage',
  'merged',
  'sites',
  'candidate',
  'company',
  'registry',
  'done',
  'failed',
];

/** Reads one message of the event stream; null for a message that is not an event of a known kind. */
export function parseEvent(raw: string): SearchEvent | null {
  try {
    const v: unknown = JSON.parse(raw);
    if (typeof v !== 'object' || v === null || !('id' in v) || !('kind' in v) || !('data' in v)) {
      return null;
    }
    // A journal written by an older version may hold kinds this interface no longer shows.
    if (typeof v.kind !== 'string' || !eventKinds.includes(v.kind)) return null;
    // The stream is our own API, checked against the contract by its tests.
    return v as SearchEvent;
  } catch {
    return null;
  }
}
