"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { SiteHeader } from "@/components/layout/site-header";
import { Icon } from "@/components/ui/icon";
import { SiteFooter } from "@/components/ui/site-footer";
import { useAuth } from "@/features/auth/auth-provider";
import { useFavorites } from "@/features/favorites/favorites-provider";
import { getFavoriteProjects } from "@/features/favorites/api";
import { ProjectCard } from "@/features/projects/components/project-card";
import { SearchBox } from "@/features/projects/components/search-box";
import { type Project } from "@/features/projects/types";
import { projectPresentation } from "@/features/projects/presentation";
import { searchProjects } from "@/features/search/data";

const PAGE_SIZE = 15;

export function SavedProjects({ renderedAt }: {
  renderedAt: number;
}) {
  const params = useSearchParams();
  const query = params.get("q") ?? "";
  const requestedPage = Number(params.get("page") || "1");
  const page = Number.isSafeInteger(requestedPage) && requestedPage > 0 ? requestedPage : 1;
  const [message, setMessage] = useState("");
  const projectListRef = useRef<HTMLDivElement>(null);
  // The server and the first browser render share the same clock snapshot.
  const [now, setNow] = useState(renderedAt);
  const toastTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const { user, loading: authLoading } = useAuth();
  const { ids: favoriteIDs, saved, ready, error: favoritesError, toggle } = useFavorites();
  const userId = user?.id ?? null;
  const [catalog, setCatalog] = useState<{
    userId: string; projects: Project[]; loading: boolean; failed: boolean;
  } | null>(null);
  // Derive the visible owner before effects run, so switching accounts cannot show stale data.
  const currentCatalog = catalog?.userId === userId ? catalog : null;
  const projects = currentCatalog?.projects;
  const backendUnavailable = !!currentCatalog?.failed;
  const loading = authLoading || (!!user && ((!ready && !favoritesError) || (ready &&
    (!currentCatalog || (currentCatalog.loading && !currentCatalog.projects.length)))));

  useEffect(() => {
    if (!userId || !ready) return;
    const controller = new AbortController();
    setCatalog((previous) => ({ userId, projects: previous?.userId === userId ? previous.projects : [], loading: true, failed: false }));
    void getFavoriteProjects(controller.signal).then((items) => {
      if (!controller.signal.aborted) setCatalog({ userId, projects: items, loading: false, failed: false });
    }).catch(() => {
      if (!controller.signal.aborted) setCatalog((previous) => ({
        userId, projects: previous?.userId === userId ? previous.projects : [], loading: false, failed: true,
      }));
    });
    return () => controller.abort();
  }, [userId, ready, favoriteIDs]);

  const savedProjects = useMemo(() => {
    const byId = new Map((projects ?? []).map(project => [project.id, project]));
    return favoriteIDs.map((id): Project => {
      const existing = byId.get(id);
      if (existing) return existing;
      // Keep saved items visible even when they are missing from the current feed.
      const example = searchProjects.find(project => project.id === id);
      return {
        id, fullName: id, ...projectPresentation(id),
        description: example?.description ?? "已收藏的 GitHub 项目",
        language: example?.language ?? "未指定语言", stars: null,
        topics: example && "topics" in example ? example.topics : [],
        disabled: false, fork: false, isTemplate: false, archived: false, dataAvailable: false,
      };
    });
  }, [projects, favoriteIDs]);
  const visible = useMemo(() => {
    const term = query.trim().toLocaleLowerCase();
    return savedProjects.filter((project) =>
      (!term || `${project.id} ${project.displayName} ${project.description} ${project.githubDescription ?? ""} ${(project.topics ?? []).join(" ")} ${project.language}`.toLocaleLowerCase().includes(term)),
    );
  }, [savedProjects, query]);

  const totalPages = Math.max(1, Math.ceil(visible.length / PAGE_SIZE));
  const currentPage = Math.min(page, totalPages);
  const pageStart = (currentPage - 1) * PAGE_SIZE;
  const pageProjects = visible.slice(pageStart, pageStart + PAGE_SIZE);
  const returnParams = new URLSearchParams();
  if (query) returnParams.set("q", query);
  if (currentPage > 1) returnParams.set("page", String(currentPage));
  const detailReturnTo = `/saved${returnParams.size ? `?${returnParams}` : ""}`;

  useEffect(() => {
    const updateTime = () => setNow(Date.now());
    updateTime();
    const timer = window.setInterval(updateTime, 60_000);
    return () => window.clearInterval(timer);
  }, [renderedAt]);

  useEffect(() => () => {
    if (toastTimer.current) clearTimeout(toastTimer.current);
  }, []);

  function updateFilters(nextQuery: string, nextPage: number, push = false) {
    const url = new URL(window.location.href);
    if (nextQuery) url.searchParams.set("q", nextQuery); else url.searchParams.delete("q");
    if (nextPage > 1) url.searchParams.set("page", String(nextPage)); else url.searchParams.delete("page");
    if (push) window.history.pushState(null, "", url.href);
    else window.history.replaceState(null, "", url.href);
  }

  function resetFilters() {
    updateFilters("", 1);
  }

  function changePage(nextPage: number) {
    updateFilters(query, Math.max(1, Math.min(nextPage, totalPages)), true);
    projectListRef.current?.focus({ preventScroll: true });
    projectListRef.current?.scrollIntoView({
      block: "start",
      behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "instant" : "smooth",
    });
  }

  async function toggleSaved(id: string) {
    const wasSaved = saved.has(id);
    if (!await toggle(id)) return;
    setMessage(wasSaved ? "已移除" : "已收藏");
    if (toastTimer.current) clearTimeout(toastTimer.current);
    toastTimer.current = setTimeout(() => setMessage(""), 1800);
  }

  const emptySaved = favoriteIDs.length === 0;
  const needsLogin = !authLoading && !user;

  return (
    <>
      <SiteHeader active="saved" onResetSaved={resetFilters} />
      <main className="shell">
        <h1 className="sr-only">GitDaily · 我的收藏</h1>
        <section className="hero fade-in" aria-label="搜索收藏项目"><SearchBox query={query} onQueryChange={(value) => updateFilters(value, 1)} /></section>
        <section className="feed" aria-label="收藏项目">
          {backendUnavailable && <p className="data-notice" role="status">收藏项目暂时无法连接，请稍后刷新。</p>}
          {favoritesError && <p className="data-notice" role="alert">{favoritesError}</p>}
          <div ref={projectListRef} className="project-list" id="project-list" tabIndex={-1} aria-label={`项目列表，第 ${currentPage} 页`} aria-live="polite">
            {loading ? <div className="empty" role="status"><p>正在加载收藏…</p></div> : pageProjects.map((project) => <ProjectCard key={project.id} project={project} now={now} saved={saved.has(project.id)} onToggleSaved={toggleSaved} detailReturnTo={detailReturnTo} />)}
            {!loading && !visible.length && <div className="empty">
              <div className="empty-icon"><Icon name={emptySaved ? "bookmark" : "search"} /></div>
              <h2>{needsLogin ? "登录后查看收藏" : emptySaved ? "暂无收藏" : "没有找到项目"}</h2>
              {needsLogin ? <Link className="empty-action" href={`/login?return_to=${encodeURIComponent("/saved")}`}>立即登录<Icon name="arrow" /></Link> : emptySaved ? <Link className="empty-action" href="/daily">查看每日推荐</Link> : <button type="button" id="reset-feed" onClick={resetFilters}>清除筛选</button>}
            </div>}
          </div>
          {!loading && totalPages > 1 && <nav className="pagination" aria-label="项目分页">
            <span className="pagination-summary">第 {pageStart + 1}–{pageStart + pageProjects.length} 项，共 {visible.length} 个项目</span>
            <div className="pagination-controls">
              <button type="button" className="pagination-button previous" aria-controls="project-list" disabled={currentPage === 1} onClick={() => changePage(currentPage - 1)}><Icon name="chevron" />上一页</button>
              <span className="pagination-position" role="status" aria-label={`第 ${currentPage} 页，共 ${totalPages} 页`}>{currentPage} / {totalPages}</span>
              <button type="button" className="pagination-button next" aria-controls="project-list" disabled={currentPage === totalPages} onClick={() => changePage(currentPage + 1)}>下一页<Icon name="chevron" /></button>
            </div>
          </nav>}
        </section>
      </main>
      <SiteFooter note="数据来源：GitHub · 每小时更新" />
      <div className={`toast${message ? " show" : ""}`} id="toast" role="status" aria-atomic="true">{message && <Icon name="check" />}<span>{message}</span></div>
    </>
  );
}
