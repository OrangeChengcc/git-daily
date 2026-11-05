import type { components } from "@/lib/api/generated";
import { browserRequest } from "@/lib/api/browser";
import { ApiError, readJson, type ApiRequestOptions } from "@/lib/api/request";

type StarErrorCode = components["schemas"]["SiteRepositoryStarError"]["code"];

// The user-specific Star endpoint is separate from the public repository totals.
const endpoint = "/api/v1/site/repository/star";

export class RepositoryStarError extends ApiError {
  constructor(status: number, public readonly code?: StarErrorCode, retryAfter = 0) {
    super(status, code, retryAfter);
  }
}

async function starRequest(options: ApiRequestOptions): Promise<Response> {
  try {
    return await browserRequest(endpoint, options);
  } catch (error) {
    if (error instanceof ApiError && error.kind === "http") {
      throw new RepositoryStarError(error.status, error.code as StarErrorCode | undefined, error.retryAfter);
    }
    throw error;
  }
}

function readStarred(value: unknown): boolean {
  if (!value || typeof value !== "object" || typeof (value as { starred?: unknown }).starred !== "boolean") {
    throw new Error("Invalid GitDaily Star response");
  }
  return (value as { starred: boolean }).starred;
}

export async function getRepositoryStar(signal?: AbortSignal): Promise<boolean> {
  const response = await starRequest({ signal });
  return readStarred(await readJson(response));
}

export async function starRepository(signal?: AbortSignal): Promise<void> {
  const response = await starRequest({ method: "PUT", signal });
  if (response.status !== 204 && !readStarred(await readJson(response))) {
    throw new Error("GitDaily Star was not confirmed");
  }
}
