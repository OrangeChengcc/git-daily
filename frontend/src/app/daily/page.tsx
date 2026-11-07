import type { Metadata } from "next";
import { getDailyRecommendations } from "@/features/daily/api";
import { DailyRecommendations } from "@/features/daily/components/daily-recommendations";
import { dailyDate, parseDailyDate } from "@/features/daily/calendar";

export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: "每日推荐 · GitDaily",
  description: "每天发现值得关注的开源项目，收藏喜欢的灵感。",
};

export default async function DailyPage({ searchParams }: {
  searchParams: Promise<{ date?: string | string[] }>;
}) {
  const params = await searchParams;
  const today = dailyDate(new Date());
  const date = parseDailyDate(params.date, today);
  const data = await getDailyRecommendations(date);
  return <DailyRecommendations
    key={data.date}
    date={data.date}
    today={data.today}
    startDate={data.startDate}
    projects={data.projects}
    backendUnavailable={data.backendUnavailable}
  />;
}
