"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { BrandMark } from "@/components/ui/brand-mark";
import { Icon } from "@/components/ui/icon";
import { ThemeToggle } from "@/components/ui/theme-toggle";
import { SiteFooter } from "@/components/ui/site-footer";
import { AuthMenu } from "@/features/auth/components/auth-menu";
import { useAuth } from "@/features/auth/auth-provider";
import { useFavorites } from "@/features/favorites/favorites-provider";
import { ProjectCard } from "@/features/projects/components/project-card";
import { SearchBox } from "@/features/projects/components/search-box";
import { type Category, type Project } from "@/features/projects/types";
import { projectPresentation } from "@/features/projects/presentation";
import { searchProjects } from "@/features/search/data";
import { top100Projects } from "@/features/trending/top100-data";

const PAGE_SIZE = 15;

export function SavedProjects({ projects, categories: projectCategories, unavailable, backendUnavailable, renderedAt }: {
  projects: readonly Project[];
  categories: readonly string[];
  unavailable: boolean;
  backendUnavailable: boolean;
  renderedAt: number;
}) {
  const [category, setCategory] = useState<Category>("全部");
  const [query, setQuery] = useState("");
  const [page, setPage] = useState(1);
  const [message, setMessage] = useState("");
  const projectListRef = useRef<HTMLDivElement>(null);
  // The server and the first browser render share the same clock snapshot.
  const [now, setNow] = useState(renderedAt);
  const toastTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const { user, loading: authLoading } = useAuth();
  const { ids: favoriteIDs, saved, error: favoritesError, toggle } = useFavorites();

  const savedProjects = useMemo(() => {
    const byId = new Map(projects.map(project => [project.id, project]));
    return favoriteIDs.map((id): Project => {
      const existing = byId.get(id);
      if (existing) return existing;
      // Keep saved items visible even when they are missing from the current feed.
      const example = searchProjects.find(project => project.id === id) ?? top100Projects.find(project => project.id === id);
      return {
        id, fullName: id, ...projectPresentation(id),
        description: example?.description ?? "已收藏的 GitHub 项目",
        category: "未分类", language: example?.language ?? "未指定语言", stars: null,
        topics: example && "topics" in example ? example.topics : [],
        disabled: false, fork: false, isTemplate: false, archived: false, dataAvailable: false,
      };
    });
  }, [projects, favoriteIDs]);
  const categories = ["全部", ...new Set([...projectCategories, ...savedProjects.map(project => project.category)])];

  const visible = useMemo(() => {
    const term = query.trim().toLocaleLowerCase();
    return savedProjects.filter((project) =>
      (category === "全部" || project.category === category) &&
      (!term || `${project.id} ${project.displayName} ${project.description} ${project.githubDescription ?? ""} ${(project.topics ?? []).join(" ")} ${project.language} ${project.category}`.toLocaleLowerCase().includes(term)),
    );
  }, [savedProjects, category, query]);

  const totalPages = Math.max(1, Math.ceil(visible.length / PAGE_SIZE));
  const currentPage = Math.min(page, totalPages);
  const pageStart = (currentPage - 1) * PAGE_SIZE;
  const pageProjects = visible.slice(pageStart, pageStart + PAGE_SIZE);

  useEffect(() => {
    const updateTime = () => setNow(Date.now());
    updateTime();
    const timer = window.setInterval(updateTime, 60_000);
    return () => window.clearInterval(timer);
  }, [renderedAt]);

  useEffect(() => () => {
    if (toastTimer.current) clearTimeout(toastTimer.current);
  }, []);

  function resetFilters() {
    setCategory("全部");
    setQuery("");
    setPage(1);
  }

  function changePage(nextPage: number) {
    setPage(Math.max(1, Math.min(nextPage, totalPages)));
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
      <header className="header-wrap">
        <div className="header shell">
          <Link className="brand" id="home-link" href="/daily" aria-label="GitDaily 首页"><BrandMark /></Link>
          <div className="header-right">
            <nav className="nav" aria-label="主导航">
              <Link className="nav-button" href="/daily">每日推荐</Link>
              <Link className="nav-button" href="/search">搜索</Link>
              <Link className="nav-button" href="/trending">Trending</Link>
              <button type="button" className="nav-button active" aria-current="page" onClick={resetFilters}>
                收藏 <span className="saved-count" id="saved-count" hidden={!saved.size}>{saved.size}</span>
              </button>
            </nav>
            <AuthMenu /><ThemeToggle />
          </div>
        </div>
      </header>
      <main className="shell">
        <h1 className="sr-only">GitDaily · 我的收藏</h1>
        <section className="hero fade-in" aria-label="搜索收藏项目"><SearchBox query={query} onQueryChange={(value) => { setQuery(value); setPage(1); }} /></section>
        <section className="feed" aria-label="收藏项目">
          <div className="toolbar">
            <div className="tabs" role="group" aria-label="项目分类">
              {categories.map((item) => <button type="button" key={item} className={`tab${category === item ? " active" : ""}`} data-category={item} aria-pressed={category === item} onClick={() => { setCategory(item); setPage(1); }}>{item}</button>)}
            </div>
          </div>
          {unavailable && <p className="data-notice" role="status">{backendUnavailable ? "项目服务暂时无法连接，请稍后刷新。" : "部分 GitHub 数据暂时无法更新，正在显示已保存的数据。"}</p>}
          {favoritesError && <p className="data-notice" role="alert">{favoritesError}</p>}
          <div ref={projectListRef} className="project-list" id="project-list" tabIndex={-1} aria-label={`项目列表，第 ${currentPage} 页`} aria-live="polite">
            {pageProjects.map((project) => <ProjectCard key={project.id} project={project} now={now} saved={saved.has(project.id)} onToggleSaved={toggleSaved} />)}
            {!visible.length && <div className="empty">
              <div className="empty-icon"><Icon name={emptySaved ? "bookmark" : "search"} /></div>
              <h2>{needsLogin ? "登录后查看收藏" : emptySaved ? "暂无收藏" : "没有找到项目"}</h2>
              {needsLogin ? <Link className="empty-action" href={`/login?return_to=${encodeURIComponent("/saved")}`}>立即登录<Icon name="arrow" /></Link> : emptySaved ? <Link className="empty-action" href="/daily">查看每日推荐</Link> : <button type="button" id="reset-feed" onClick={resetFilters}>清除筛选</button>}
            </div>}
          </div>
          {totalPages > 1 && <nav className="pagination" aria-label="项目分页">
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
