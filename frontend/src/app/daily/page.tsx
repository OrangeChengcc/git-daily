import type { Metadata } from "next";
import { getProjects } from "@/features/projects/api";
import { DailyRecommendations } from "@/features/daily/components/daily-recommendations";
import { dailyDate, selectDailyProjects } from "@/features/daily/selection";
import { parseDailyDate } from "@/features/daily/calendar";

export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: "每日推荐 · GitDaily",
  description: "每天探索 20 个开源项目，收藏值得关注的灵感。",
};

export default async function DailyPage({ searchParams }: {
  searchParams: Promise<{ date?: string | string[] }>;
}) {
  const [data, params] = await Promise.all([getProjects(), searchParams]);
  const today = dailyDate(new Date());
  const date = parseDailyDate(params.date, today);
  return <DailyRecommendations
    key={date}
    date={date}
    today={today}
    projects={selectDailyProjects(data.projects, date)}
    unavailable={data.unavailable}
    backendUnavailable={data.backendUnavailable}
  />;
}
