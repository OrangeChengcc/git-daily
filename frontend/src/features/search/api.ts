import type { components } from "@/lib/api/generated";
import { browserJson } from "@/lib/api/browser";
import { ApiError } from "@/lib/api/request";

export type SearchResponse = components["schemas"]["SearchResponse"];
export type SearchInspiration = components["schemas"]["SearchInspiration"];

export async function getSearchInspirations(signal: AbortSignal): Promise<SearchInspiration[]> {
  const data = await browserJson<{ items?: SearchInspiration[] }>("/api/v1/search/inspirations", { signal, timeoutMs: 5000 });
  if (!data || !Array.isArray(data.items)) return [];
  return data.items.filter(item => item &&
    typeof item.id === "number" && typeof item.label === "string" &&
    typeof item.query === "string" && typeof item.highlighted === "boolean");
}

export async function searchProjects(query: string, signal: AbortSignal): Promise<SearchResponse> {
  const data = await browserJson<SearchResponse>(`/api/v1/search?q=${encodeURIComponent(query)}`, { signal, timeoutMs: 12000 });
  if (!data || typeof data.query !== "string" || !Array.isArray(data.projects) ||
      !["hybrid", "keyword"].includes(data.mode) || typeof data.degraded !== "boolean" ||
      !data.projects.every(p => p && typeof p.id === "string" && typeof p.description === "string" &&
        typeof p.language === "string" && Array.isArray(p.topics) && p.topics.every(t => typeof t === "string"))) {
    throw new ApiError(200, undefined, 0, "invalid_response");
  }
  return data;
}
