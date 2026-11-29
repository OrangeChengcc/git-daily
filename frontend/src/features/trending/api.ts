import "server-only";
import { apiGet } from "@/lib/api/client";
import type { Period } from "./data";
import { TOP100_LIMIT, TOP100_PAGE_SIZE } from "./top100-data";
import { parseTop100Response, parseTrendingResponse, type Top100Data, type TrendingData } from "./response";

export type { Top100Data, TrendingData, TrendingItem } from "./response";

export async function getTrending(period: Period): Promise<TrendingData> {
  try {
    const response = await apiGet(`/api/v1/trending?${new URLSearchParams({ period })}`);
    return parseTrendingResponse(response, period);
  } catch {
    return { projects: [], period, page: 1, pageSize: 15, total: 0, unavailable: true, updatedAt: null, backendUnavailable: true };
  }
}

export async function getTop100(requestedPage: number): Promise<Top100Data> {
  const page = Number.isSafeInteger(requestedPage) ? Math.max(1, Math.min(requestedPage, TOP100_LIMIT / TOP100_PAGE_SIZE)) : 1;
  try {
    const response = await apiGet(`/api/v1/top100?${new URLSearchParams({ page: String(page) })}`);
    return parseTop100Response(response, page);
  } catch {
    return { projects: [], page: 1, pageSize: TOP100_PAGE_SIZE, total: 0, unavailable: true, updatedAt: null, backendUnavailable: true };
  }
}
