"use client";

import Link from "next/link";
import { BrandMark } from "@/components/ui/brand-mark";
import { useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { Icon } from "@/components/ui/icon";
import { HeaderUtilities } from "@/components/ui/header-utilities";
import { SiteFooter } from "@/components/ui/site-footer";
import { AuthMenu } from "@/features/auth/components/auth-menu";
import { useFavorites } from "@/features/favorites/favorites-provider";
import { ProjectCard } from "@/features/projects/components/project-card";
import type { Top100Data, TrendingData } from "../api";
import { periods } from "../data";
import { TOP100_PAGE_SIZE } from "../top100-data";

type TrendingProps = { renderedAt: number } & (
  | (TrendingData & { board?: "trending" })
  | (Top100Data & { board: "top100" })
);

const rankingDateFormat = new Intl.DateTimeFormat("zh-CN", {
  timeZone: "Asia/Shanghai", year: "numeric", month: "2-digit", day: "2-digit",
});

export function Trending(props: TrendingProps) {
  const top100 = props.board === "top100";
  const projects = props.projects;
  const top100Projects = top100 ? (props as Top100Data).projects : [];
  const trendingProjects = top100 ? [] : (props as TrendingData).projects;
  const period = top100 ? "daily" : props.period;
  const unavailable = props.unavailable;
  const backendUnavailable = props.backendUnavailable;
  const { renderedAt } = props;
  const currentPage = top100 ? props.page : 1;
  const pageStart = top100 ? (currentPage - 1) * TOP100_PAGE_SIZE : 0;
  const pageProjects = top100Projects;
  const totalProjects = top100 ? props.total : 0;
  const totalPages = top100 ? Math.max(1, Math.ceil(totalProjects / TOP100_PAGE_SIZE)) : 1;
  const router = useRouter();
  const periodInfo = periods.find((item) => item.value === period)!;
  const [message, setMessage] = useState("");
  const toastTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const projectListRef = useRef<HTMLDivElement>(null);
  const previousPage = useRef(currentPage);

  useEffect(() => {
    if (previousPage.current === currentPage) return;
    previousPage.current = currentPage;
    if (!top100) return;
    projectListRef.current?.focus({ preventScroll: true });
    projectListRef.current?.scrollIntoView({ block: "start", behavior: "instant" });
  }, [currentPage, top100]);

  const { saved, toggle } = useFavorites();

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

  async function toggleSaved(id: string) {
    const wasSaved = saved.has(id);
    if (!await toggle(id)) return;
    setMessage(wasSaved ? "已移除" : "已收藏");
    if (toastTimer.current) clearTimeout(toastTimer.current);
    toastTimer.current = setTimeout(() => setMessage(""), 1800);
  }

  return <>
    <header className="header-wrap"><div className="header shell">
      <Link className="brand" href="/daily" prefetch={false} aria-label="GitDaily 首页"><BrandMark /></Link>
      <div className="header-right"><nav className="nav" aria-label="主导航">
        <Link className="nav-button" href="/daily">每日推荐</Link>
        <Link className="nav-button" href="/search">搜索</Link>
        <Link className="nav-button active" href="/trending" aria-current="page">Trending</Link>
        <Link className="nav-button" href="/saved" prefetch={false}>收藏 <span className="saved-count" hidden={!saved.size}>{saved.size}</span></Link>
      </nav><AuthMenu /><HeaderUtilities /></div>
    </div></header>
    <main className="shell trending-page">
      <section className="hero trending-hero fade-in">
        <h1>{top100 ? "GitHub Top100" : "Github Trending"}</h1>
        <p>Discover trending projects and community favorites on GitHub.</p>
      </section>
      <section className="feed" aria-label={top100 ? "Top100 热门项目" : `${periodInfo.label}趋势项目`}>
        <div className="toolbar">
          <nav className="tabs trending-tabs" aria-label="项目榜单">
            {periods.map((item) => <Link key={item.value} className={`tab${!top100 && period === item.value ? " active" : ""}`} href={`/trending?period=${item.value}`} aria-current={!top100 && period === item.value ? "page" : undefined} scroll={false}>{item.label}</Link>)}
            <span className="trending-tab-divider" aria-hidden="true" />
            <Link className={`tab${top100 ? " active" : ""}`} href="/trending?board=top100" aria-current={top100 ? "page" : undefined} scroll={false}>Top100</Link>
          </nav>
        </div>
        {top100 && props.updatedAt && <p className="data-notice">排名每周更新 · 本期榜单更新于 <time dateTime={props.updatedAt}>{rankingDateFormat.format(new Date(props.updatedAt))}</time></p>}
        {top100 && unavailable && projects.length > 0 && <p className="data-notice" role="status">榜单或部分项目资料暂时无法更新，当前展示已保存的数据。</p>}
        {!top100 && unavailable && projects.length > 0 && <p className="data-notice" role="status">榜单暂时无法更新，当前展示上次获取的数据。</p>}
        <div ref={projectListRef} className="project-list" id="trending-list" tabIndex={-1} aria-label={top100 ? `Top100 项目列表，第 ${currentPage} 页` : `${periodInfo.label}趋势项目列表`} aria-live="polite">
          {top100 ? pageProjects.map((project) => <ProjectCard key={project.id} project={project} now={renderedAt} saved={saved.has(project.id)} onToggleSaved={toggleSaved} rank={project.rank} />) : trendingProjects.map((project) => <ProjectCard key={project.id} project={project} now={renderedAt} saved={saved.has(project.id)} onToggleSaved={toggleSaved} growth={{ count: project.growth, label: periodInfo.growth }} />)}
          {(!projects.length || (top100 && !pageProjects.length)) && <div className="empty">
            <div className="empty-icon"><Icon name="star" /></div>
            <h2>{backendUnavailable ? (top100 ? "项目服务暂时无法连接" : "趋势服务暂时无法连接") : unavailable ? (top100 ? "Top100 数据正在同步" : "趋势数据正在同步") : "暂无趋势项目"}</h2>
            <button type="button" onClick={() => router.refresh()}>刷新</button>
          </div>}
        </div>
        {top100 && totalProjects > 0 && <nav className="pagination top100-pagination" aria-label="Top100 分页">
          <span className="pagination-summary">第 {pageStart + 1}–{pageStart + pageProjects.length} 项，共 {totalProjects} 个项目</span>
          <div className="pagination-controls">
            <button type="button" className="pagination-button previous" aria-controls="trending-list" disabled={currentPage === 1} onClick={() => router.push(`/trending?board=top100&page=${currentPage - 1}`, { scroll: false })}><Icon name="chevron" />上一页</button>
            <div className="pagination-pages">
              {Array.from({ length: totalPages }, (_, index) => index + 1).map((page) => <Link key={page} className="pagination-page" href={`/trending?board=top100&page=${page}`} aria-label={`第 ${page} 页，共 ${totalPages} 页`} aria-current={page === currentPage ? "page" : undefined} scroll={false}>{page}</Link>)}
            </div>
            <button type="button" className="pagination-button next" aria-controls="trending-list" disabled={currentPage === totalPages} onClick={() => router.push(`/trending?board=top100&page=${currentPage + 1}`, { scroll: false })}>下一页<Icon name="chevron" /></button>
          </div>
        </nav>}
      </section>
    </main>
    <SiteFooter note={top100 ? "数据来源：GitHub · 后端同步" : "数据来源：GitHub Trending"} />
    <div className={`toast${message ? " show" : ""}`} role="status" aria-atomic="true">{message && <Icon name="check" />}<span>{message}</span></div>
  </>;
}
