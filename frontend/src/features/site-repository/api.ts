import { browserJson } from "@/lib/api/browser";
import type { components } from "@/lib/api/generated";
import { ApiError } from "@/lib/api/request";

export type SiteRepository = components["schemas"]["SiteRepository"];

export async function getSiteRepository(signal?: AbortSignal): Promise<SiteRepository> {
  const data = await browserJson<SiteRepository>("/api/v1/site/repository", { signal });
  if (!data || data.repository !== "OrangeChengcc/git-daily" ||
      !Number.isSafeInteger(data.stars) || data.stars < 0 || typeof data.unavailable !== "boolean") {
    throw new ApiError(200, undefined, 0, "invalid_response");
  }
  return data;
}
