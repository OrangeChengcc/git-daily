"use client";

import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import type { components } from "@/lib/api/generated";

type SiteRepository = components["schemas"]["SiteRepository"];

type RepositoryState = {
  stars: number | null;
  unavailable: boolean;
  refresh: () => Promise<void>;
};

const RepositoryContext = createContext<RepositoryState>({ stars: null, unavailable: false, refresh: async () => {} });

export function RepositoryProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<Omit<RepositoryState, "refresh">>({ stars: null, unavailable: false });
  const refreshRef = useRef<(() => Promise<void>) | null>(null);
  const refresh = useCallback(() => refreshRef.current?.() ?? Promise.resolve(), []);

  useEffect(() => {
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    let revision = 0;
    async function load() {
      clearTimeout(timer);
      const request = ++revision;
      let delay = 10 * 60_000;
      try {
        const response = await fetch("/api/v1/site/repository", {
          cache: "no-store",
          signal: AbortSignal.any([controller.signal, AbortSignal.timeout(8000)]),
        });
        if (!response.ok) throw new Error("Repository unavailable");
        const payload: SiteRepository = await response.json();
        if (!payload || payload.repository !== "OrangeChengcc/git-daily" ||
            !Number.isSafeInteger(payload.stars) || payload.stars < 0 || typeof payload.unavailable !== "boolean") {
          throw new Error("Invalid repository response");
        }
        if (!controller.signal.aborted && request === revision) setState({ stars: payload.stars, unavailable: payload.unavailable });
        if (payload.unavailable) delay = 60_000;
      } catch {
        if (!controller.signal.aborted && request === revision) setState((current) => ({ ...current, unavailable: true }));
        delay = 60_000;
      } finally {
        if (!controller.signal.aborted && request === revision) timer = setTimeout(() => void load(), delay);
      }
    }
    refreshRef.current = load;
    void load();
    return () => { controller.abort(); clearTimeout(timer); refreshRef.current = null; };
  }, []);

  return <RepositoryContext.Provider value={{ ...state, refresh }}>{children}</RepositoryContext.Provider>;
}

export function useRepository() {
  return useContext(RepositoryContext);
}
