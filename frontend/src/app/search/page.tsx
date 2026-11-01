import type { Metadata } from "next";
import { Suspense } from "react";
import { InspirationSearch } from "@/features/search/components/inspiration-search";

export const metadata: Metadata = {
  title: "搜索 · GitDaily",
  description: "从一个想法开始，探索值得关注的开源项目。",
};

export default function SearchPage() {
  return <Suspense fallback={<main className="shell"><p role="status">正在加载搜索…</p></main>}><InspirationSearch /></Suspense>;
}
