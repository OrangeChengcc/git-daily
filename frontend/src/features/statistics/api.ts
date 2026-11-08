import { browserJson } from "@/lib/api/browser";
import type { components } from "@/lib/api/generated";
import { ApiError } from "@/lib/api/request";

export type SiteStatistics = components["schemas"]["SiteStatistics"];

let proof: { id: string; token: string } | undefined;

export async function recordVisit(visitId: string, signal?: AbortSignal): Promise<SiteStatistics> {
  if (proof?.id !== visitId) {
    const issued = await browserJson<{ visitToken: string }>(`/api/stats/visit-token?visitId=${encodeURIComponent(visitId)}`, { signal });
    if (!issued || typeof issued.visitToken !== "string" || !issued.visitToken) throw new ApiError(200, undefined, 0, "invalid_response");
    proof = { id: visitId, token: issued.visitToken };
  }
  let data: SiteStatistics;
  try {
    data = await browserJson<SiteStatistics>("/api/stats/visits", {
      method: "POST", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ visitId, visitToken: proof.token }), signal,
    });
  } catch (error) {
    // Another new tab may have initialized the shared cookie, or the proof expired.
    // The provider's retry keeps the document ID while obtaining a fresh proof.
    if (error instanceof ApiError && error.status === 403 && proof?.id === visitId) proof = undefined;
    throw error;
  }
  if (!data || !Number.isSafeInteger(data.totalVisits) || data.totalVisits < 0 ||
      !Number.isSafeInteger(data.totalRegisteredUsers) || data.totalRegisteredUsers < 0) {
    throw new ApiError(200, undefined, 0, "invalid_response");
  }
  return data;
}
