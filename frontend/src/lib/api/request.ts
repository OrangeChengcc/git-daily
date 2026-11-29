export type ApiErrorKind = "http" | "network" | "timeout" | "aborted" | "invalid_response";

export class ApiError extends Error {
  constructor(
    public readonly status: number,
    public readonly code?: string,
    public readonly retryAfter = 0,
    public readonly kind: ApiErrorKind = "http",
  ) {
    // Backend messages may contain internal or untrusted text. UI copy belongs to features.
    super(`API request failed (${kind})`);
    this.name = kind === "aborted" ? "AbortError" : kind === "timeout" ? "TimeoutError" : "ApiError";
  }
}

export type ApiRequestOptions = RequestInit & { timeoutMs?: number };

function transportError(error: unknown, signal?: AbortSignal): ApiError {
  const reason: unknown = signal?.aborted ? signal.reason : error;
  const name = reason instanceof Error ? reason.name : "";
  const kind = name === "TimeoutError" ? "timeout" : signal?.aborted || name === "AbortError" ? "aborted" : "network";
  return new ApiError(0, undefined, 0, kind);
}

function retryAfterSeconds(response: Response): number {
  const value = response.headers.get("Retry-After");
  if (value !== null) {
    const seconds = Number(value);
    if (Number.isSafeInteger(seconds) && seconds >= 0 && value.trim() !== "") return seconds;
    // Retry-After also allows an HTTP date.
    if (!/^\s*[+-]?[\d.]+\s*$/.test(value)) {
      const date = Date.parse(value);
      if (Number.isFinite(date)) return Math.max(0, Math.ceil((date - Date.now()) / 1000));
    }
  }
  return response.status === 429 ? 60 : 0;
}

/** Shared transport only: no automatic retries, business caching, or UI messages. */
export async function request(input: string | URL, options: ApiRequestOptions = {}): Promise<Response> {
  const { timeoutMs = 8000, signal: callerSignal, ...init } = options;
  const timeout = AbortSignal.timeout(timeoutMs);
  const signal = callerSignal ? AbortSignal.any([callerSignal, timeout]) : timeout;
  let response: Response;
  try {
    signal.throwIfAborted();
    response = await fetch(input, { cache: "no-store", ...init, signal });
  } catch (error) {
    throw transportError(error, signal);
  }
  if (!response.ok) {
    const payload: unknown = await response.json().catch(() => null);
    const code = payload && typeof payload === "object" && "code" in payload && typeof payload.code === "string"
      ? payload.code : undefined;
    throw new ApiError(response.status, code, retryAfterSeconds(response));
  }
  return response;
}

/** Types describe the contract; feature modules still validate business fields. */
export async function readJson<T = unknown>(response: Response): Promise<T> {
  try {
    return await response.json() as T;
  } catch (error) {
    if (error instanceof SyntaxError) throw new ApiError(response.status, undefined, 0, "invalid_response");
    throw transportError(error);
  }
}

export async function requestJson<T = unknown>(input: string | URL, options?: ApiRequestOptions): Promise<T> {
  return readJson<T>(await request(input, options));
}
export function invalidResponseError(): ApiError {
  return new ApiError(200, undefined, 0, "invalid_response");
}
