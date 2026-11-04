import type { components } from "@/lib/api/generated";

export type SearchResponse = components["schemas"]["SearchResponse"];
export type SearchInspiration = components["schemas"]["SearchInspiration"];

export async function searchProjects(query: string, signal: AbortSignal): Promise<SearchResponse> {
  const response = await fetch(`/api/v1/search?q=${encodeURIComponent(query)}`, { signal, cache: "no-store" });
  if (!response.ok) throw new Error("搜索暂时不可用，请稍后重试。");
  const data = await response.json() as SearchResponse;
  if (typeof data.query !== "string" || !Array.isArray(data.projects) ||
      !["hybrid", "keyword"].includes(data.mode) || typeof data.degraded !== "boolean" ||
      !data.projects.every(p => typeof p.id === "string" && typeof p.description === "string" &&
        typeof p.language === "string" && Array.isArray(p.topics) && p.topics.every(t => typeof t === "string"))) {
    throw new Error("搜索结果暂时不可用，请重试。");
  }
  return data;
}
