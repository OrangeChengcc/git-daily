"use client";

import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { useAuth } from "@/features/auth/auth-provider";

type FavoritesState = {
  ids: string[];
  saved: Set<string>;
  loading: boolean;
  error: string;
  toggle: (projectId: string) => Promise<boolean>;
  refresh: () => Promise<void>;
};

const FavoritesContext = createContext<FavoritesState | null>(null);

function login() {
  const returnTo = `${window.location.pathname}${window.location.search}`;
  window.location.assign(`/login?return_to=${encodeURIComponent(returnTo)}`);
}

export function FavoritesProvider({ children }: { children: ReactNode }) {
  const { user, loading: authLoading } = useAuth();
  const [ids, setIds] = useState<string[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const activeUserID = useRef<string | null>(null);

  useEffect(() => {
    activeUserID.current = user?.id ?? null;
    if (!user) setIds([]);
  }, [user]);

  const refresh = useCallback(async () => {
    if (!user) {
      setIds([]);
      setError("");
      return;
    }
    const requestUserID = user.id;
    setLoading(true);
    try {
      // Show stored favorites even if GitHub is temporarily unavailable.
      for (const sync of [false, true]) {
        const response = await fetch(sync ? "/api/v1/me/favorites/sync" : "/api/v1/me/favorites", {
          method: sync ? "POST" : "GET", cache: "no-store", signal: AbortSignal.timeout(15000),
        });
        if (response.status === 409) throw new Error("GitHub authorization required");
        if (!response.ok) throw new Error("Favorites unavailable");
        const data: unknown = await response.json();
        if (!data || typeof data !== "object" || !Array.isArray((data as { projectIds?: unknown }).projectIds) ||
            !(data as { projectIds: unknown[] }).projectIds.every((id) => typeof id === "string")) {
          throw new Error("Invalid favorites response");
        }
        if (activeUserID.current === requestUserID) {
          setIds((data as { projectIds: string[] }).projectIds);
          setError("");
        }
      }
    } catch (caught) {
      if (activeUserID.current === requestUserID) setError(caught instanceof Error && caught.message === "GitHub authorization required" ? "请退出后重新登录 GitHub，以开启 Star 同步。" : "收藏加载失败，请重试。");
    } finally {
      setLoading(false);
    }
  }, [user]);

  useEffect(() => {
    if (authLoading) return;
    void refresh();
  }, [authLoading, refresh]);

  const toggle = useCallback(async (projectId: string) => {
    if (!user) {
      login();
      return false;
    }
    const requestUserID = user.id;
    const wasSaved = ids.includes(projectId);
    const previous = ids;
    const next = wasSaved ? ids.filter((id) => id !== projectId) : [projectId, ...ids];
    if (activeUserID.current !== requestUserID) return false;
    setIds(next);
    setError("");
    try {
      const response = await fetch("/api/v1/me/favorites", {
        method: wasSaved ? "DELETE" : "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ projectId }),
        signal: AbortSignal.timeout(8000),
      });
      if (response.status === 403) throw new Error("GitHub Star authorization rejected");
      if (!response.ok) throw new Error("Favorite update failed");
      return true;
    } catch (caught) {
      if (activeUserID.current === requestUserID) {
        setIds(previous);
        setError(caught instanceof Error && caught.message === "GitHub Star authorization rejected" ? "GitHub 拒绝了 Star 操作，请重新连接并确认 public_repo 权限。" : "收藏保存失败，请重试。");
      }
      return false;
    }
  }, [ids, user]);

  const value = useMemo(() => ({ ids, saved: new Set(ids), loading, error, toggle, refresh }), [ids, loading, error, toggle, refresh]);
  return <FavoritesContext.Provider value={value}>{children}</FavoritesContext.Provider>;
}

export function useFavorites() {
  const value = useContext(FavoritesContext);
  if (!value) throw new Error("useFavorites requires FavoritesProvider");
  return value;
}
