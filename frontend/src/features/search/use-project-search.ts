"use client";

import { useCallback, useEffect, useState } from "react";
import { getSearchInspirations, searchProjects, type SearchInspiration, type SearchResponse } from "./api";

type SearchState = { query: string; loading: boolean; data?: SearchResponse; error?: string };

export function useProjectSearch(query: string) {
  const [attempt, setAttempt] = useState(0);
  const [state, setState] = useState<SearchState>({ query: "", loading: false });
  const retry = useCallback(() => setAttempt((value) => value + 1), []);

  useEffect(() => {
    if (!query) { setState({ query: "", loading: false }); return; }
    const controller = new AbortController();
    setState({ query, loading: true });
    searchProjects(query, controller.signal)
      .then(data => { if (!controller.signal.aborted) setState({ query, loading: false, data }); })
      .catch(() => { if (!controller.signal.aborted) setState({ query, loading: false, error: "搜索暂时不可用，请稍后重试。" }); });
    return () => controller.abort();
  }, [query, attempt]);

  const current = state.query === query;
  const loading = !!query && (!current || state.loading);
  return {
    loading, retry,
    data: current && !loading ? state.data : undefined,
    error: current ? state.error : undefined,
  };
}

export function useSearchInspirations() {
  const [items, setItems] = useState<SearchInspiration[]>([]);
  useEffect(() => {
    const controller = new AbortController();
    getSearchInspirations(controller.signal)
      .then(data => { if (!controller.signal.aborted) setItems(data); })
      .catch(() => { /* Suggestions may fail independently of project search. */ });
    return () => controller.abort();
  }, []);
  return items;
}
