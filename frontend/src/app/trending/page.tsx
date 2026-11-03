import type { Metadata } from "next";
import { Trending } from "@/features/trending/components/trending";
import { getTop100, getTrending } from "@/features/trending/api";
import { parsePeriod } from "@/features/trending/data";
import { parseTop100Page } from "@/features/trending/top100-data";

export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: "Trending · GitDaily",
  description: "发现 GitHub 今日、本周、本月趋势项目，探索 Top100 热门项目。",
};

export default async function TrendingPage({ searchParams }: {
  searchParams: Promise<{ period?: string | string[]; board?: string | string[]; page?: string | string[] }>;
}) {
  const params = await searchParams;
  if (params.board === "top100") {
    const page = parseTop100Page(typeof params.page === "string" ? params.page : null);
    const data = await getTop100(page);
    return <Trending board="top100" {...data} renderedAt={Date.now()} />;
  }
  const period = parsePeriod(typeof params.period === "string" ? params.period : null);
  const data = await getTrending(period);
  return <Trending {...data} renderedAt={Date.now()} />;
}
