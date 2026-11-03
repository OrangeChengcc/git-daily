"use client";

import { createContext, useContext, useEffect, useMemo, useSyncExternalStore, type ReactNode } from "react";
import { useAuth } from "@/features/auth/auth-provider";
import { useRepository } from "./repository-provider";
import { RepositoryStarStore } from "./star-store";

const StarContext = createContext<RepositoryStarStore | null>(null);

export function RepositoryStarProvider({ children }: { children: ReactNode }) {
  const { user } = useAuth();
  const { refresh } = useRepository();
  const userId = user?.id ?? null;
  // A new identity gets a new, empty store immediately, including during render.
  const store = useMemo(() => new RepositoryStarStore(userId, { onStarred: () => { void refresh(); } }), [userId, refresh]);
  useEffect(() => () => store.cancel(), [store]);
  return <StarContext.Provider value={store}>{children}</StarContext.Provider>;
}

export function useRepositoryStar() {
  const store = useContext(StarContext);
  if (!store) throw new Error("useRepositoryStar requires RepositoryStarProvider");
  const snapshot = useSyncExternalStore(store.subscribe, store.getSnapshot, store.getSnapshot);
  return { ...snapshot, check: store.check, star: store.star, clearExpiredLimit: store.clearExpiredLimit };
}
