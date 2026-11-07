"use client";

import { useEffect, useRef, useState } from "react";
import { Icon } from "@/components/ui/icon";
import { useFavorites } from "./favorites-provider";

export function useFavoriteFeedback() {
  const { saved, toggle, error } = useFavorites();
  const [notice, setNotice] = useState("");
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const pending = useRef(new Set<string>());
  const latest = useRef(0);

  useEffect(() => () => {
    ++latest.current;
    if (timer.current) clearTimeout(timer.current);
  }, []);

  async function toggleSaved(id: string) {
    if (pending.current.has(id)) return;
    const wasSaved = saved.has(id);
    const action = ++latest.current;
    pending.current.add(id);
    if (timer.current) clearTimeout(timer.current);
    setNotice(wasSaved ? "正在取消收藏…" : "正在收藏…");
    const success = await toggle(id);
    pending.current.delete(id);
    if (action !== latest.current) return;
    setNotice(success ? (wasSaved ? "已取消收藏" : "已收藏") : "");
    if (success) timer.current = setTimeout(() => setNotice(""), 2200);
  }

  return { saved, toggleSaved, message: error || notice, error: !!error };
}

export function FavoriteFeedback({ message, error }: { message: string; error: boolean }) {
  const success = message === "已收藏" || message === "已取消收藏";
  return <div className={`toast${message ? " show" : ""}`} role={error ? "alert" : "status"} aria-atomic="true">
    {message && !error && <Icon name={success ? "check" : "clock"} />}<span>{message}</span>
  </div>;
}
