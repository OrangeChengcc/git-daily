import type { Metadata } from "next";
import { Trending } from "@/features/trending/components/trending";
import { getTrending } from "@/features/trending/api";
import { parsePeriod } from "@/features/trending/data";

export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: "Trending · GitDaily",
  description: "查看 GitHub Trending 今日、本周与本月榜单前 15 个开源项目。",
};

export default async function TrendingPage({ searchParams }: {
  searchParams: Promise<{ period?: string | string[]; page?: string | string[] }>;
}) {
  const params = await searchParams;
  const period = parsePeriod(typeof params.period === "string" ? params.period : null);
  const data = await getTrending(period);
  return <Trending {...data} renderedAt={Date.now()} />;
}
