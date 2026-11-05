import { request, requestJson, type ApiRequestOptions } from "./request";

// Browser features call the website origin; next.config.ts forwards supported paths to Go.
function endpoint(path: string): string {
  if (!path.startsWith("/api/") || path.includes("\\")) throw new Error("Expected a same-origin API path");
  return path;
}

export function browserRequest(path: string, options?: ApiRequestOptions): Promise<Response> {
  return request(endpoint(path), { ...options, credentials: "same-origin" });
}

export function browserJson<T = unknown>(path: string, options?: ApiRequestOptions): Promise<T> {
  return requestJson<T>(endpoint(path), { ...options, credentials: "same-origin" });
}
