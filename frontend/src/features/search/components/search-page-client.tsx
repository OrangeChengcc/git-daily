"use client";

import { useSearchParams } from "next/navigation";
import { Suspense, useEffect, useRef, useState, type FormEvent } from "react";
import { Icon } from "@/components/ui/icon";
import { SiteFooter } from "@/components/layout/site-footer";
import { FavoriteFeedback, useFavoriteFeedback } from "@/features/favorites/favorite-feedback";
import { ProjectCard } from "@/features/projects/components/project-card";
import { projectPresentation } from "@/features/projects/presentation";
import type { Project } from "@/features/projects/types";
import { useProjectSearch } from "../use-project-search";

// Only URL synchronization waits for router state; the search form renders immediately.
function SearchQuerySync({ onChange }: { onChange: (query: string) => void }) {
  const params = useSearchParams();
  const submitted = (params.get("q") ?? "").trim().slice(0, 120);
  useEffect(() => { onChange(submitted); }, [submitted, onChange]);
  return null;
}

export function SearchPageClient() {
  const [submitted, setSubmitted] = useState("");
  const [query, setQuery] = useState(submitted);
  const inputRef = useRef<HTMLInputElement>(null);
  const { saved, toggleSaved, message, error: favoriteError } = useFavoriteFeedback();
  const [now, setNow] = useState(() => Date.now());
  const { loading, data, error, retry } = useProjectSearch(submitted);
  const results = data?.projects ?? [];
  const projectCards = results.map((project): Project => ({
    ...project,
    description: project.description.trim() || "中文简介待生成",
    ...projectPresentation(project.id, project.githubName, project.fullName),
  }));
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 60_000);
    return () => window.clearInterval(timer);
  }, []);

  useEffect(() => { setQuery(submitted); }, [submitted]);

  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      if (event.isComposing) return;
      const target = event.target;
      const editing = target instanceof HTMLElement && (target.matches("input, textarea, select") || target.isContentEditable);
      if (((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") ||
        (event.key === "/" && !editing && !event.metaKey && !event.ctrlKey && !event.altKey)) {
        event.preventDefault();
        inputRef.current?.focus();
      }
      if (event.key === "Escape" && document.activeElement === inputRef.current) inputRef.current?.blur();
    }
    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, []);

  function commitSearch(next: string) {
    if (next === submitted && next) retry();
    const url = new URL(window.location.href);
    if (next) url.searchParams.set("q", next); else url.searchParams.delete("q");
    if (url.href !== window.location.href) window.history.pushState(null, "", url.href);
  }

  function search(value: string) {
    const next = value.trim().slice(0, 120);
    setQuery(next);
    commitSearch(next);
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    search(query);
  }

  return <>
    <Suspense fallback={null}><SearchQuerySync onChange={setSubmitted} /></Suspense>
    <main className={`inspiration-page${submitted ? " has-results" : ""}`}>
      <section className="search-stage" aria-label="搜索">
        <div className="inspiration-center fade-in">
          <h1>从一个想法开始</h1>
          <form className="inspiration-form" role="search" onSubmit={submit}>
            <Icon name="search" />
            <input ref={inputRef} type="search" name="q" aria-label="搜索开源项目" placeholder="项目名称、关键词，或一个想法" autoComplete="off" maxLength={120} value={query} onChange={event => setQuery(event.target.value)} />
            {query && <button type="button" className="inspiration-clear" aria-label="清空搜索" onClick={() => { search(""); inputRef.current?.focus(); }}><Icon name="close" /></button>}
            <button type="submit" className="inspiration-submit" aria-label="搜索"><Icon name="arrow" /></button>
          </form>
        </div>
      </section>
      {submitted && <section className="shell inspiration-results" aria-label="搜索结果" aria-busy={loading}>
        <div className="inspiration-results-heading"><h2>关于「{submitted}」</h2><span role="status">{loading ? "正在搜索…" : error ? "搜索失败" : `${results.length} 个相关项目`}</span></div>
        {!loading && !error && data?.degraded && <p className="inspiration-demo-note" role="status">语义搜索暂时不可用，当前展示关键词匹配结果。</p>}
        {loading ? <p role="status">正在寻找相关的开源项目…</p> : error ? <div className="empty inspiration-empty"><p role="alert">{error}</p><button type="button" onClick={() => retry()}>重新搜索</button></div> : <>
        {projectCards.length ? <div className="project-list search-project-list">{projectCards.map(project => <ProjectCard key={project.id} project={project} now={now} saved={saved.has(project.id)} onToggleSaved={toggleSaved} detailReturnTo={`/search?q=${encodeURIComponent(submitted)}`} />)}</div> : <div className="empty inspiration-empty"><div className="empty-icon"><Icon name="search" /></div><h2>还没有找到相关项目</h2><p>换个关键词，或更具体地描述你想完成的事情。</p></div>}
        </>}
      </section>}
    </main>
    <SiteFooter />
    <FavoriteFeedback message={message} error={favoriteError} />
  </>;
}
