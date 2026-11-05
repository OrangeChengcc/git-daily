"use client";

import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { getSiteRepository } from "./api";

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
        const payload = await getSiteRepository(controller.signal);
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
