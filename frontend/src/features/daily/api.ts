import "server-only";
import { apiGet, ApiError } from "@/lib/api/client";
import { dailyDate } from "./calendar";
import { parseDailyResponse, type DailyPageData } from "./response";

export async function getDailyRecommendations(date: string): Promise<DailyPageData> {
  try {
    let response: unknown;
    try {
      response = await apiGet(`/api/v1/daily?${new URLSearchParams({ date })}`);
    } catch (error) {
      // Old bookmarks before the configured launch date return to today's page.
      if (!(error instanceof ApiError) || error.status !== 400) throw error;
      response = await apiGet("/api/v1/daily");
    }
    return parseDailyResponse(response);
  } catch {
    return {
      date,
      today: dailyDate(new Date()),
      startDate: "2026-11-06",
      projects: [],
      unavailable: true,
      backendUnavailable: true,
    };
  }
}
