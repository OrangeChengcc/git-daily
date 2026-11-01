"use client";

import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import type { components } from "@/lib/api/generated";

type SiteStatistics = components["schemas"]["SiteStatistics"];
type StatisticsState = { totals: SiteStatistics | null; error: boolean; retry: () => Promise<void> };
const StatisticsContext = createContext<StatisticsState | null>(null);

export function StatisticsProvider({ children }: { children: ReactNode }) {
  const [totals, setTotals] = useState<SiteStatistics | null>(null);
  const [error, setError] = useState(false);
  const visitId = useRef<string | null>(null);
  const revision = useRef(0);

  const record = useCallback(async () => {
    // The root layout persists across client navigation. A reload creates a new ID;
    // Strict Mode effects and network retries reuse this document's ID.
    visitId.current ??= crypto.randomUUID();
    const id = visitId.current;
    const request = ++revision.current;
    setError(false);
    for (let attempt = 0; attempt < 2; attempt++) {
      try {
        const response = await fetch("/api/stats/visits", {
          method: "POST", headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ visitId: id }), cache: "no-store", signal: AbortSignal.timeout(8000),
        });
        if (!response.ok) throw new Error("Statistics unavailable");
        const data: SiteStatistics = await response.json();
        if (!Number.isSafeInteger(data.totalVisits) || data.totalVisits < 0 ||
            !Number.isSafeInteger(data.totalRegisteredUsers) || data.totalRegisteredUsers < 0) {
          throw new Error("Invalid statistics response");
        }
        if (request === revision.current) setTotals(data);
        return;
      } catch {
        if (request !== revision.current) return;
        if (attempt === 1) setError(true);
        else await new Promise((resolve) => setTimeout(resolve, 1000));
      }
      if (request !== revision.current) return;
    }
  }, []);

  useEffect(() => {
    void record();
    return () => { ++revision.current; };
  }, [record]);

  return <StatisticsContext.Provider value={{ totals, error, retry: record }}>{children}</StatisticsContext.Provider>;
}

export function useStatistics() {
  const statistics = useContext(StatisticsContext);
  if (!statistics) throw new Error("useStatistics requires StatisticsProvider");
  return statistics;
}
