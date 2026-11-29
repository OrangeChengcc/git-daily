import type { Metadata } from "next";
import { SearchPageClient } from "@/features/search/components/search-page-client";

export const metadata: Metadata = {
  title: "搜索 · GitDaily",
  description: "按项目名称关键词与跨语言语义混合检索开源项目。",
};

export default function SearchPage() {
  return <SearchPageClient />;
}
