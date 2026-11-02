"use client";

import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";

type RecommendationState = {
  counts: Record<string, number>;
  recommended: Set<string>;
  toggle: (projectId: string) => boolean;
};

const RecommendationsContext = createContext<RecommendationState | null>(null);
const countsKey = "gitdaily-recommendation-counts";
const mineKey = "gitdaily-recommended";

function readCounts(): Record<string, number> {
  try {
    const parsed: unknown = JSON.parse(window.localStorage.getItem(countsKey) || "{}");
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) return {};
    return Object.fromEntries(Object.entries(parsed).filter(([, value]) => Number.isSafeInteger(value) && (value as number) > 0));
  } catch { return {}; }
}

function readMine(): Set<string> {
  try {
    const parsed: unknown = JSON.parse(window.localStorage.getItem(mineKey) || "[]");
    return new Set(Array.isArray(parsed) ? parsed.filter((id): id is string => typeof id === "string") : []);
  } catch { return new Set(); }
}

export function RecommendationsProvider({ children }: { children: ReactNode }) {
  const [counts, setCounts] = useState<Record<string, number>>({});
  const [recommended, setRecommended] = useState<Set<string>>(new Set());

  useEffect(() => {
    setCounts(readCounts());
    setRecommended(readMine());
  }, []);

  const toggle = useCallback((projectId: string) => {
    const wasRecommended = recommended.has(projectId);
    const next = new Set(recommended);
    if (wasRecommended) next.delete(projectId); else next.add(projectId);
    const nextCounts = { ...counts };
    const nextCount = (nextCounts[projectId] || 0) + (wasRecommended ? -1 : 1);
    if (nextCount > 0) nextCounts[projectId] = nextCount; else delete nextCounts[projectId];
    setRecommended(next);
    setCounts(nextCounts);
    window.localStorage.setItem(mineKey, JSON.stringify([...next]));
    window.localStorage.setItem(countsKey, JSON.stringify(nextCounts));
    return !wasRecommended;
  }, [counts, recommended]);

  const value = useMemo(() => ({ counts, recommended, toggle }), [counts, recommended, toggle]);
  return <RecommendationsContext.Provider value={value}>{children}</RecommendationsContext.Provider>;
}

export function useRecommendations() {
  const value = useContext(RecommendationsContext);
  if (!value) throw new Error("useRecommendations requires RecommendationsProvider");
  return value;
}
