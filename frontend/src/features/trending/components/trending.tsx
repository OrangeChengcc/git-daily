"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useMemo, useRef, useState } from "react";
import { Icon } from "@/components/ui/icon";
import { ThemeToggle } from "@/components/ui/theme-toggle";
import { SiteFooter } from "@/components/ui/site-footer";
import { AuthMenu } from "@/features/auth/components/auth-menu";
import { ProjectCard } from "@/features/projects/components/project-card";
import { usePersistentValue } from "@/hooks/use-persistent-value";
import type { TrendingData } from "../api";
import { periods } from "../data";

export function Trending({ projects, period, unavailable, backendUnavailable, renderedAt }: TrendingData & { renderedAt: number }) {
  const router = useRouter();
  const periodInfo = periods.find((item) => item.value === period)!;
  const [savedSnapshot, writeSaved] = usePersistentValue("gitdaily-saved", "[]");
  const [message, setMessage] = useState("");
  const toastTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  const saved = useMemo(() => {
    try {
      const ids: unknown = JSON.parse(savedSnapshot ?? "[]");
      return new Set<string>(Array.isArray(ids) ? ids.filter((id): id is string => typeof id === "string") : []);
    } catch { return new Set<string>(); }
  }, [savedSnapshot]);

  useEffect(() => {
    if (!unavailable) return;
    const timer = window.setInterval(() => {
      if (document.visibilityState === "visible") router.refresh();
    }, 30_000);
    return () => window.clearInterval(timer);
  }, [unavailable, router]);

  useEffect(() => () => {
    if (toastTimer.current) clearTimeout(toastTimer.current);
  }, []);

  function toggleSaved(id: string) {
    const next = new Set(saved);
    const wasSaved = next.has(id);
    if (wasSaved) next.delete(id); else next.add(id);
    const persisted = writeSaved(JSON.stringify([...next]));
    setMessage(persisted ? (wasSaved ? "已移除" : "已收藏") : "仅本次浏览有效");
    if (toastTimer.current) clearTimeout(toastTimer.current);
    toastTimer.current = setTimeout(() => setMessage(""), 1800);
  }

  return <>
    <header className="header-wrap"><div className="header shell">
      <Link className="brand" href="/" prefetch={false} aria-label="GitDaily 首页">GitDaily</Link>
      <div className="header-right"><nav className="nav" aria-label="主导航">
        <Link className="nav-button" href="/" prefetch={false}>发现</Link>
        <Link className="nav-button" href="/search">搜索</Link>
        <Link className="nav-button" href="/daily">每日推荐</Link>
        <Link className="nav-button active" href="/trending" aria-current="page">Trending</Link>
        <Link className="nav-button" href="/?view=saved" prefetch={false}>收藏 <span className="saved-count" hidden={!saved.size}>{saved.size}</span></Link>
      </nav><AuthMenu /><ThemeToggle /></div>
    </div></header>
    <main className="shell trending-page">
      <section className="hero trending-hero fade-in">
        <h1>Github Trending</h1>
        <p>See what the GitHub community is most excited about today.</p>
      </section>
      <section className="feed" aria-label={`${periodInfo.label}趋势项目`}>
        <div className="toolbar">
          <nav className="tabs" aria-label="趋势时间范围">{periods.map((item) => <Link key={item.value} className={`tab${period === item.value ? " active" : ""}`} href={`/trending?period=${item.value}`} aria-current={period === item.value ? "page" : undefined} scroll={false}>{item.label}</Link>)}</nav>
        </div>
        {unavailable && projects.length > 0 && <p className="data-notice" role="status">榜单暂时无法更新，当前展示上次获取的数据。</p>}
        <div className="project-list" id="trending-list" aria-live="polite">
          {projects.map((project) => <ProjectCard key={project.id} project={project} now={renderedAt} saved={saved.has(project.id)} onToggleSaved={toggleSaved} growth={{ count: project.growth, label: periodInfo.growth }} />)}
          {!projects.length && <div className="empty">
            <div className="empty-icon"><Icon name="star" /></div>
            <h2>{backendUnavailable ? "趋势服务暂时无法连接" : unavailable ? "趋势数据正在同步" : "暂无趋势项目"}</h2>
            <button type="button" onClick={() => router.refresh()}>刷新</button>
          </div>}
        </div>
      </section>
    </main>
    <SiteFooter note="数据来源：GitHub Trending" />
    <div className={`toast${message ? " show" : ""}`} role="status" aria-atomic="true">{message && <Icon name="check" />}<span>{message}</span></div>
  </>;
}
