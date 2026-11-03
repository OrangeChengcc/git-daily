import type { components } from "@/lib/api/generated";

type StarErrorCode = components["schemas"]["SiteRepositoryStarError"]["code"];

// The user-specific Star endpoint is separate from the public repository totals.
const endpoint = "/api/v1/site/repository/star";

export class RepositoryStarError extends Error {
  constructor(public readonly status: number, public readonly code?: StarErrorCode, public readonly retryAfter = 0) {
    super("GitDaily Star unavailable");
  }
}

async function requestError(response: Response): Promise<RepositoryStarError> {
  let code: StarErrorCode | undefined;
  const payload: unknown = await response.json().catch(() => null);
  if (payload && typeof payload === "object" && typeof (payload as { code?: unknown }).code === "string") {
    code = (payload as { code: StarErrorCode }).code;
  }
  const seconds = Number(response.headers.get("Retry-After"));
  const retryAfter = response.status === 429 ? (Number.isSafeInteger(seconds) && seconds > 0 ? seconds : 60) : 0;
  return new RepositoryStarError(response.status, code, retryAfter);
}

function readStarred(value: unknown): boolean {
  if (!value || typeof value !== "object" || typeof (value as { starred?: unknown }).starred !== "boolean") {
    throw new Error("Invalid GitDaily Star response");
  }
  return (value as { starred: boolean }).starred;
}

export async function getRepositoryStar(signal?: AbortSignal): Promise<boolean> {
  const response = await fetch(endpoint, {
    cache: "no-store",
    signal: signal ? AbortSignal.any([signal, AbortSignal.timeout(8000)]) : AbortSignal.timeout(8000),
  });
  if (!response.ok) throw await requestError(response);
  return readStarred(await response.json());
}

export async function starRepository(signal?: AbortSignal): Promise<void> {
  const response = await fetch(endpoint, {
    method: "PUT",
    signal: signal ? AbortSignal.any([signal, AbortSignal.timeout(8000)]) : AbortSignal.timeout(8000),
  });
  if (!response.ok) throw await requestError(response);
  if (response.status !== 204 && !readStarred(await response.json())) {
    throw new Error("GitDaily Star was not confirmed");
  }
}
