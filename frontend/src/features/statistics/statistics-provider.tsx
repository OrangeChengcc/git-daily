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
  const active = useRef(false);
  const inflight = useRef<Promise<void> | null>(null);

  const record = useCallback((): Promise<void> => {
    if (inflight.current) return inflight.current;

    const promise = (async () => {
      // The root layout persists across client navigation. A reload creates a new ID;
      // Strict Mode effects and network retries reuse this document's ID.
      visitId.current ??= crypto.randomUUID();
      const id = visitId.current;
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
          if (active.current) setTotals(data);
          return;
        } catch {
          if (!active.current) return;
          if (attempt === 1) setError(true);
          else await new Promise((resolve) => setTimeout(resolve, 1000));
        }
        if (!active.current) return;
      }
    })();
    inflight.current = promise;
    promise.then(
      () => { if (inflight.current === promise) inflight.current = null; },
      () => { if (inflight.current === promise) inflight.current = null; },
    );
    return promise;
  }, []);

  useEffect(() => {
    // Strict Mode reuses the pending request after its effect cleanup.
    active.current = true;
    void record();
    return () => { active.current = false; };
  }, [record]);

  return <StatisticsContext.Provider value={{ totals, error, retry: record }}>{children}</StatisticsContext.Provider>;
}

export function useStatistics() {
  const statistics = useContext(StatisticsContext);
  if (!statistics) throw new Error("useStatistics requires StatisticsProvider");
  return statistics;
}
