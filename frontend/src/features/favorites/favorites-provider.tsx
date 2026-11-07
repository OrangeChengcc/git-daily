"use client";

import { createContext, useCallback, useContext, useEffect, useMemo, useSyncExternalStore, type ReactNode } from "react";
import { useAuth } from "@/features/auth/auth-provider";
import { FavoritesStore } from "./favorites-store";

const FavoritesContext = createContext<FavoritesStore | null>(null);
const messages = {
  reauthorization_required: "请退出后重新登录 GitHub，以开启 Star 同步。",
  permission_denied: "GitHub 拒绝了 Star 操作，请重新连接并确认 public_repo 权限。",
  load_failed: "收藏加载失败，请重试。",
  write_failed: "收藏保存失败，请重试。",
};

export function FavoritesProvider({ children }: { children: ReactNode }) {
  const { user, loading } = useAuth();
  const userId = user?.id ?? null;
  const store = useMemo(() => new FavoritesStore(userId), [userId]);
  useEffect(() => {
    if (!loading) void store.initialize();
    return () => store.cancel();
  }, [store, loading]);
  return <FavoritesContext.Provider value={store}>{children}</FavoritesContext.Provider>;
}

export function useFavorites() {
  const store = useContext(FavoritesContext);
  const { user } = useAuth();
  if (!store) throw new Error("useFavorites requires FavoritesProvider");
  const snapshot = useSyncExternalStore(store.subscribe, store.getSnapshot, store.getSnapshot);
  const userId = user?.id ?? null;
  const toggle = useCallback((id: string) => {
    if (userId) return store.toggle(id);
    const returnTo = window.location.pathname + window.location.search;
    window.location.assign(`/login?return_to=${encodeURIComponent(returnTo)}`);
    return Promise.resolve(false);
  }, [store, userId]);
  return {
    ids: snapshot.ids, saved: snapshot.saved, loading: snapshot.loading, ready: snapshot.ready,
    error: snapshot.issue ? messages[snapshot.issue] : "",
    refresh: store.refresh, toggle,
  };
}
