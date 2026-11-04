import type { Metadata } from "next";
import { apiGet } from "@/lib/api/client";
import type { SearchInspiration } from "@/features/search/api";
import { Suspense } from "react";
import { InspirationSearch } from "@/features/search/components/inspiration-search";

export const metadata: Metadata = {
  title: "搜索 · GitDaily",
  description: "从一个想法开始，探索值得关注的开源项目。",
};

export default async function SearchPage() {
  let inspirations: SearchInspiration[] = [];
  try {
    const data = await apiGet("/api/v1/search/inspirations") as { items: SearchInspiration[] };
    if (Array.isArray(data.items)) inspirations = data.items.filter(item =>
      typeof item.id === "number" && typeof item.label === "string" && typeof item.query === "string" && typeof item.highlighted === "boolean");
  } catch { /* Search remains available when the inspiration service is unavailable. */ }
  return <Suspense fallback={<main className="shell"><p role="status">正在加载搜索…</p></main>}><InspirationSearch inspirations={inspirations} /></Suspense>;
}
