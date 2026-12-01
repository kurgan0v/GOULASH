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
