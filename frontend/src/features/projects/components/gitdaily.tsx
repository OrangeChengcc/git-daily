"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Icon } from "@/components/ui/icon";
import { ThemeToggle } from "@/components/ui/theme-toggle";
import { SiteFooter } from "@/components/ui/site-footer";
import { AuthMenu } from "@/features/auth/components/auth-menu";
import { ProjectCard } from "@/features/projects/components/project-card";
import { SearchBox } from "@/features/projects/components/search-box";
import { type Category, type Project, type View } from "@/features/projects/types";
import { usePersistentValue } from "@/hooks/use-persistent-value";

const PAGE_SIZE = 15;

export function GitDaily({ projects, categories: projectCategories, unavailable, backendUnavailable, renderedAt }: {
  projects: readonly Project[];
  categories: readonly string[];
  unavailable: boolean;
  backendUnavailable: boolean;
  renderedAt: number;
}) {
  const categories = ["全部", ...projectCategories];
  const searchParams = useSearchParams();
  const view: View = searchParams.get("view") === "saved" ? "saved" : "discover";
  const [category, setCategory] = useState<Category>("全部");
  const [query, setQuery] = useState("");
  const [page, setPage] = useState(1);
  const [message, setMessage] = useState("");
  const projectListRef = useRef<HTMLDivElement>(null);
  // The server and the first browser render share the same clock snapshot.
  const [now, setNow] = useState(renderedAt);
  const toastTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const [savedSnapshot, writeSaved] = usePersistentValue("gitdaily-saved", "[]");

  const saved = useMemo(() => {
    try {
      const parsed: unknown = JSON.parse(savedSnapshot ?? "[]");
      return new Set<string>(Array.isArray(parsed)
        ? parsed.filter((id): id is string => typeof id === "string" && projects.some((p) => p.id === id))
        : []);
    } catch {
      return new Set<string>();
    }
  }, [savedSnapshot, projects]);

  const visible = useMemo(() => {
    const term = query.trim().toLocaleLowerCase();
    return projects.filter((project) =>
      (view !== "saved" || saved.has(project.id)) &&
      (category === "全部" || project.category === category) &&
      (!term || `${project.id} ${project.displayName} ${project.description} ${project.githubDescription ?? ""} ${(project.topics ?? []).join(" ")} ${project.language} ${project.category}`.toLocaleLowerCase().includes(term)),
    );
  }, [projects, view, saved, category, query]);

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

  function resetFilters(nextView: View = view) {
    const url = new URL(window.location.href);
    if (nextView === "saved") url.searchParams.set("view", "saved");
    else url.searchParams.delete("view");
    if (url.href !== window.location.href) window.history.pushState(null, "", url.href);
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

  function toggleSaved(id: string) {
    const next = new Set(saved);
    const wasSaved = next.has(id);
    if (wasSaved) next.delete(id); else next.add(id);
    const persisted = writeSaved(JSON.stringify([...next]));
    setMessage(persisted ? (wasSaved ? "已移除" : "已收藏") : "仅本次浏览有效");
    if (toastTimer.current) clearTimeout(toastTimer.current);
    toastTimer.current = setTimeout(() => setMessage(""), 1800);
  }

  const emptySaved = view === "saved" && saved.size === 0;

  return (
    <>
      <header className="header-wrap">
        <div className="header shell">
          <a className="brand" id="home-link" href="#" aria-label="GitDaily 首页" onClick={(event) => {
            event.preventDefault();
            resetFilters("discover");
            window.scrollTo({ top: 0, behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "instant" : "smooth" });
          }}>GitDaily</a>
          <div className="header-right">
            <nav className="nav" aria-label="主导航">
              <button type="button" className={`nav-button${view === "discover" ? " active" : ""}`} data-view="discover" aria-current={view === "discover" ? "page" : undefined} onClick={() => resetFilters("discover")}>发现</button>
              <Link className="nav-button" href="/search">搜索</Link>
              <Link className="nav-button" href="/daily">每日推荐</Link>
              <Link className="nav-button" href="/trending">Trending</Link>
              <button type="button" className={`nav-button${view === "saved" ? " active" : ""}`} data-view="saved" aria-current={view === "saved" ? "page" : undefined} onClick={() => resetFilters("saved")}>
                收藏 <span className="saved-count" id="saved-count" hidden={!saved.size}>{saved.size}</span>
              </button>
            </nav>
            <AuthMenu /><ThemeToggle />
          </div>
        </div>
      </header>
      <main className="shell">
        <h1 className="sr-only">GitDaily · 每日开源精选</h1>
        <section className="hero fade-in" aria-label="项目搜索"><SearchBox query={query} onQueryChange={(value) => { setQuery(value); setPage(1); }} /></section>
        <section className="feed" aria-label={view === "saved" ? "收藏项目" : "开源项目"}>
          <div className="toolbar">
            <div className="tabs" role="group" aria-label="项目分类">
              {categories.map((item) => <button type="button" key={item} className={`tab${category === item ? " active" : ""}`} data-category={item} aria-pressed={category === item} onClick={() => { setCategory(item); setPage(1); }}>{item}</button>)}
            </div>
          </div>
          {unavailable && <p className="data-notice" role="status">{backendUnavailable ? "项目服务暂时无法连接，请稍后刷新。" : "部分 GitHub 数据暂时无法更新，正在显示已保存的数据。"}</p>}
          <div ref={projectListRef} className="project-list" id="project-list" tabIndex={-1} aria-label={`项目列表，第 ${currentPage} 页`} aria-live="polite">
            {pageProjects.map((project) => <ProjectCard key={project.id} project={project} now={now} saved={saved.has(project.id)} onToggleSaved={toggleSaved} />)}
            {!visible.length && !backendUnavailable && <div className="empty">
              <div className="empty-icon"><Icon name={emptySaved ? "bookmark" : "search"} /></div>
              <h2>{emptySaved ? "暂无收藏" : "没有找到项目"}</h2>
              <button type="button" id="reset-feed" onClick={() => resetFilters(emptySaved ? "discover" : view)}>{emptySaved ? "发现项目" : "清除筛选"}</button>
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
