"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { Icon } from "@/components/ui/icon";
import { ProjectCard } from "@/features/projects/components/project-card";
import { SearchBox } from "@/features/projects/components/search-box";
import { type Category, type Project, type View } from "@/features/projects/types";
import { usePersistentValue } from "@/hooks/use-persistent-value";

export function GitDaily({ projects, categories: projectCategories, unavailable, backendUnavailable, renderedAt }: {
  projects: readonly Project[];
  categories: readonly string[];
  unavailable: boolean;
  backendUnavailable: boolean;
  renderedAt: number;
}) {
  const categories = ["全部", ...projectCategories];
  const [view, setView] = useState<View>("discover");
  const [category, setCategory] = useState<Category>("全部");
  const [query, setQuery] = useState("");
  const [message, setMessage] = useState("");
  // The server and the first browser render share the same clock snapshot.
  const [now, setNow] = useState(renderedAt);
  const toastTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const [savedSnapshot, writeSaved] = usePersistentValue("gitdaily-saved", "[]");
  const [themeSnapshot, writeTheme] = usePersistentValue("gitdaily-theme", "light");
  const dark = themeSnapshot === "dark";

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

  useEffect(() => {
    const updateTime = () => setNow(Date.now());
    updateTime();
    const timer = window.setInterval(updateTime, 60_000);
    return () => window.clearInterval(timer);
  }, [renderedAt]);

  useEffect(() => {
    if (themeSnapshot === null) return;
    document.documentElement.dataset.theme = dark ? "dark" : "light";
    document.querySelector('meta[name="theme-color"]')?.setAttribute("content", dark ? "#000000" : "#fbfbfd");
  }, [dark, themeSnapshot]);

  useEffect(() => () => {
    if (toastTimer.current) clearTimeout(toastTimer.current);
  }, []);

  function resetFilters(nextView: View = view) {
    setView(nextView);
    setCategory("全部");
    setQuery("");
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
              <button type="button" className={`nav-button${view === "saved" ? " active" : ""}`} data-view="saved" aria-current={view === "saved" ? "page" : undefined} onClick={() => resetFilters("saved")}>
                收藏 <span className="saved-count" id="saved-count" hidden={!saved.size}>{saved.size}</span>
              </button>
            </nav>
            <button type="button" className="theme-toggle" id="theme-toggle" aria-label={dark ? "切换到浅色模式" : "切换到深色模式"} aria-pressed={dark} onClick={() => writeTheme(dark ? "light" : "dark")}>
              <Icon name={dark ? "sun" : "moon"} />
            </button>
          </div>
        </div>
      </header>
      <main className="shell">
        <h1 className="sr-only">GitDaily · 每日开源精选</h1>
        <section className="hero fade-in" aria-label="项目搜索"><SearchBox query={query} onQueryChange={setQuery} /></section>
        <section className="feed" aria-label={view === "saved" ? "收藏项目" : "开源项目"}>
          <div className="toolbar">
            <div className="tabs" role="group" aria-label="项目分类">
              {categories.map((item) => <button type="button" key={item} className={`tab${category === item ? " active" : ""}`} data-category={item} aria-pressed={category === item} onClick={() => setCategory(item)}>{item}</button>)}
            </div>
          </div>
          {unavailable && <p className="data-notice" role="status">{backendUnavailable ? "项目服务暂时无法连接，请稍后刷新。" : "部分 GitHub 数据暂时无法更新，正在显示已保存的数据。"}</p>}
          <div className="project-list" id="project-list" aria-live="polite">
            {visible.map((project) => <ProjectCard key={project.id} project={project} now={now} saved={saved.has(project.id)} onToggleSaved={toggleSaved} />)}
            {!visible.length && !backendUnavailable && <div className="empty">
              <div className="empty-icon"><Icon name={emptySaved ? "bookmark" : "search"} /></div>
              <h2>{emptySaved ? "暂无收藏" : "没有找到项目"}</h2>
              <button type="button" id="reset-feed" onClick={() => resetFilters(emptySaved ? "discover" : view)}>{emptySaved ? "发现项目" : "清除筛选"}</button>
            </div>}
          </div>
        </section>
      </main>
      <footer className="footer-wrap"><div className="footer shell"><a href="https://www.orangecc.space" target="_blank" rel="noopener noreferrer">© 2026 Chenglintao</a><span>数据来源：GitHub · 每小时更新</span></div></footer>
      <div className={`toast${message ? " show" : ""}`} id="toast" role="status" aria-atomic="true">{message && <Icon name="check" />}<span>{message}</span></div>
    </>
  );
}
