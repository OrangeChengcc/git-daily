import { browserJson, browserRequest } from "@/lib/api/browser";
import type { components } from "@/lib/api/generated";
import { ApiError } from "@/lib/api/request";

export type AuthResponse = components["schemas"]["AuthResponse"];

export async function getAuth(signal?: AbortSignal): Promise<AuthResponse> {
  const data = await browserJson<AuthResponse>("/api/auth/me", { signal });
  if (!data || typeof data.loginEnabled !== "boolean" || (data.user !== null &&
      (!data.user || typeof data.user.id !== "string" || typeof data.user.githubLogin !== "string" ||
        !Number.isSafeInteger(data.user.registrationNumber) || data.user.registrationNumber < 1))) {
    throw new ApiError(200, undefined, 0, "invalid_response");
  }
  return data;
}

export async function logoutSession(signal?: AbortSignal): Promise<void> {
  await browserRequest("/api/auth/logout", { method: "POST", signal });
}

// OAuth starts with browser navigation so redirects and Set-Cookie work normally.
export function githubLoginUrl(returnTo: string): string {
  return `/api/auth/github?return_to=${encodeURIComponent(returnTo)}`;
}
