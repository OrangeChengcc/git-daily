import type { components } from "@/lib/api/generated";
import { browserJson } from "@/lib/api/browser";
import { ApiError, invalidResponseError } from "@/lib/api/request";
import { isValidProject } from "@/features/projects/response";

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
      !data.projects.every(p => isValidProject(p))) {
    throw invalidResponseError();
  }
  return data;
}
