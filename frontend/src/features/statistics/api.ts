import { browserJson } from "@/lib/api/browser";
import type { components } from "@/lib/api/generated";
import { ApiError } from "@/lib/api/request";

export type SiteStatistics = components["schemas"]["SiteStatistics"];

export async function recordVisit(visitId: string, signal?: AbortSignal): Promise<SiteStatistics> {
  const data = await browserJson<SiteStatistics>("/api/stats/visits", {
    method: "POST", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ visitId }), signal,
  });
  if (!data || !Number.isSafeInteger(data.totalVisits) || data.totalVisits < 0 ||
      !Number.isSafeInteger(data.totalRegisteredUsers) || data.totalRegisteredUsers < 0) {
    throw new ApiError(200, undefined, 0, "invalid_response");
  }
  return data;
}
