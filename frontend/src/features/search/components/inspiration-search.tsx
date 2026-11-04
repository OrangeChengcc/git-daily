"use client";

import Link from "next/link";
import { BrandMark } from "@/components/ui/brand-mark";
import { useSearchParams } from "next/navigation";
import { useEffect, useRef, useState, type CSSProperties, type FormEvent } from "react";
import { Icon } from "@/components/ui/icon";
import { HeaderUtilities } from "@/components/ui/header-utilities";
import { SiteFooter } from "@/components/ui/site-footer";
import { AuthMenu } from "@/features/auth/components/auth-menu";
import { useFavorites } from "@/features/favorites/favorites-provider";
import { useRecommendations } from "@/features/recommendations/recommendations-provider";
import { projectPresentation } from "@/features/projects/presentation";
import { projectDetailHref } from "@/features/projects/links";
import { inspirationPositions } from "../data";
import { searchProjects, type SearchResponse, type SearchInspiration } from "../api";

export function InspirationSearch({ inspirations = [] }: { inspirations?: SearchInspiration[] }) {
  const params = useSearchParams();
  const submitted = (params.get("q") ?? "").trim().slice(0, 120);
  const [query, setQuery] = useState(submitted);
  const inputRef = useRef<HTMLInputElement>(null);
  const { saved } = useFavorites();
  const { counts: recommendationCounts } = useRecommendations();
  const savedCount = saved.size;
  const [attempt, setAttempt] = useState(0);
  const [state, setState] = useState<{ query: string; loading: boolean; data?: SearchResponse; error?: string }>({ query: "", loading: false });
  const loading = !!submitted && (state.query !== submitted || state.loading);
  const results = state.query === submitted && !loading ? state.data?.projects ?? [] : [];
  const error = state.query === submitted ? state.error : undefined;

  useEffect(() => {
    if (!submitted) { setState({ query: "", loading: false }); return; }
    const controller = new AbortController();
    let cancelled = false;
    const timer = window.setTimeout(() => controller.abort(), 12000);
    setState({ query: submitted, loading: true });
    searchProjects(submitted, controller.signal)
      .then(data => { if (!cancelled) setState({ query: submitted, loading: false, data }); })
      .catch(() => { if (!cancelled) setState({ query: submitted, loading: false, error: "搜索暂时不可用，请稍后重试。" }); })
      .finally(() => window.clearTimeout(timer));
    return () => { cancelled = true; controller.abort(); window.clearTimeout(timer); };
  }, [submitted, attempt]);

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

  function search(value: string) {
    const next = value.trim().slice(0, 120);
    setQuery(next);
    if (next === submitted && next) setAttempt(value => value + 1);
    const url = new URL(window.location.href);
    if (next) url.searchParams.set("q", next); else url.searchParams.delete("q");
    if (url.href !== window.location.href) window.history.pushState(null, "", url.href);
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    search(query);
  }

  function useInspiration(value: string) {
    search(value);
    inputRef.current?.focus({ preventScroll: true });
  }

  return <>
    <header className="header-wrap"><div className="header shell">
      <Link className="brand" href="/daily" prefetch={false} aria-label="GitDaily 首页"><BrandMark /></Link>
      <div className="header-right"><nav className="nav" aria-label="主导航">
        <Link className="nav-button" href="/daily" prefetch={false}>每日推荐</Link>
        <Link className="nav-button active" href="/search" aria-current="page">搜索</Link>
        <Link className="nav-button" href="/trending" prefetch={false}>Trending</Link>
        <Link className="nav-button" href="/saved" prefetch={false}>收藏 <span className="saved-count" hidden={!savedCount}>{savedCount}</span></Link>
      </nav><AuthMenu /><HeaderUtilities /></div>
    </div></header>
    <main className={`inspiration-page${submitted ? " has-results" : ""}`}>
      <section className="search-stage" aria-label="搜索与灵感">
        <div className="inspiration-center fade-in">
          <h1>从一个想法开始</h1>
          <form className="inspiration-form" role="search" onSubmit={submit}>
            <Icon name="search" />
            <input ref={inputRef} type="search" name="q" aria-label="搜索开源项目" placeholder="项目、工具，或一个想法" autoComplete="off" maxLength={120} value={query} onChange={event => setQuery(event.target.value)} />
            {query && <button type="button" className="inspiration-clear" aria-label="清空搜索" onClick={() => { search(""); inputRef.current?.focus(); }}><Icon name="close" /></button>}
            <button type="submit" className="inspiration-submit" aria-label="搜索"><Icon name="arrow" /></button>
          </form>
        </div>
        <div className="inspiration-field" role="group" aria-label="灵感墙，点击词条搜索相关项目">
          {inspirations.map((item, index) => {
            const slot = inspirationPositions[index % inspirationPositions.length];
            return <button
            type="button"
            className={`inspiration-float ${slot.kind} ${item.highlighted ? "featured" : slot.tone}`}
            key={item.id}
            data-band={slot.y < 20 || slot.y > 85 ? "outer" : "inner"}
            style={{
              "--idea-x": `${slot.x}%`, "--idea-y": `${slot.y}%`,
              "--float-x": `${index % 2 ? -8 : 10}px`, "--float-y": `${index % 3 ? -10 : 8}px`,
              "--float-duration": `${14 + index % 5 * 2}s`, "--float-delay": `${-index * 2.7}s`,
            } as CSSProperties}
            aria-label={`搜索：${item.label}`}
            onClick={() => useInspiration(item.query)}
          ><span>{item.label}</span><Icon name="arrow" /></button>; })}
        </div>
      </section>
      {submitted && <section className="shell inspiration-results" aria-label="搜索结果" aria-busy={loading}>
        <div className="inspiration-results-heading"><h2>关于「{submitted}」</h2><span role="status">{loading ? "正在搜索…" : error ? "搜索失败" : `${results.length} 个相关项目`}</span></div>
        {!loading && !error && state.data?.degraded && <p className="inspiration-demo-note" role="status">语义搜索暂时不可用，当前展示关键词匹配结果。</p>}
        {loading ? <p role="status">正在寻找相关的开源项目…</p> : error ? <div className="empty inspiration-empty"><p role="alert">{error}</p><button type="button" onClick={() => setAttempt(value => value + 1)}>重新搜索</button></div> : <>
        {results.length ? <div className="project-list">{results.map(project => {
          const presentation = projectPresentation(project.id, project.githubName, project.fullName);
          return <article className="project inspiration-result" key={project.id} style={{ "--repo-bg": presentation.background, "--repo-fg": presentation.foreground } as CSSProperties}>
            <Link className="repo-icon" href={projectDetailHref(project.id)} prefetch={false} aria-label={`查看 ${presentation.displayName} 项目详情`}>{presentation.letter}</Link>
            <div className="project-main"><Link className="project-name" href={projectDetailHref(project.id)} prefetch={false}>{presentation.displayName}<Icon name="arrow" /></Link><p className="inspiration-result-owner">{project.id}</p><p className="inspiration-result-description">{project.description}</p><div className="project-meta"><span>{project.language}</span>{project.topics.map(topic => <span key={topic}>{topic}</span>)}{recommendationCounts[project.id] ? <span className="inspiration-result-recommendations">推荐 {recommendationCounts[project.id]}</span> : null}</div></div>
          </article>;
        })}</div> : <div className="empty inspiration-empty"><div className="empty-icon"><Icon name="search" /></div><h2>还没有找到相关项目</h2><p>换个关键词，或更具体地描述你想完成的事情。</p><button type="button" onClick={() => useInspiration("AI")}>探索 AI 项目</button></div>}
        </>}
      </section>}
    </main>
    <SiteFooter />
  </>;
}
