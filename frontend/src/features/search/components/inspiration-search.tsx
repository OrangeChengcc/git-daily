"use client";

import Link from "next/link";
import { BrandMark } from "@/components/ui/brand-mark";
import { useSearchParams } from "next/navigation";
import { useEffect, useMemo, useRef, useState, type CSSProperties, type FormEvent } from "react";
import { Icon } from "@/components/ui/icon";
import { ThemeToggle } from "@/components/ui/theme-toggle";
import { SiteFooter } from "@/components/ui/site-footer";
import { AuthMenu } from "@/features/auth/components/auth-menu";
import { useFavorites } from "@/features/favorites/favorites-provider";
import { useRecommendations } from "@/features/recommendations/recommendations-provider";
import { projectPresentation } from "@/features/projects/presentation";
import { projectDetailHref } from "@/features/projects/links";
import { findSearchProjects, inspirationRows, suggestedQueries } from "../data";

export function InspirationSearch() {
  const params = useSearchParams();
  const submitted = (params.get("q") ?? "").trim().slice(0, 120);
  const [query, setQuery] = useState(submitted);
  const [paused, setPaused] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);
  const { saved } = useFavorites();
  const { counts: recommendationCounts } = useRecommendations();
  const savedCount = saved.size;
  const results = useMemo(() => [...findSearchProjects(submitted)].sort((a, b) => (recommendationCounts[b.id] || 0) - (recommendationCounts[a.id] || 0)), [submitted, recommendationCounts]);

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
      </nav><AuthMenu /><ThemeToggle /></div>
    </div></header>
    <main className={`inspiration-page${submitted ? " has-results" : ""}`}>
      <section className={`search-stage${paused ? " is-paused" : ""}`} aria-label="搜索与灵感">
        <div className="inspiration-center fade-in">
          <h1>从一个想法开始</h1>
          <p className="inspiration-subtitle">下一个值得探索的项目，也许就藏在你的灵感里。</p>
          <form className="inspiration-form" role="search" onSubmit={submit}>
            <Icon name="search" />
            <input ref={inputRef} type="search" name="q" aria-label="搜索开源项目" placeholder="项目、工具，或一个想法" autoComplete="off" maxLength={120} value={query} onChange={event => setQuery(event.target.value)} />
            {query && <button type="button" className="inspiration-clear" aria-label="清空搜索" onClick={() => { search(""); inputRef.current?.focus(); }}><Icon name="close" /></button>}
            <button type="submit" className="inspiration-submit" aria-label="搜索"><Icon name="arrow" /></button>
          </form>
          <div className="inspiration-suggestions"><span>试试</span>{suggestedQueries.map(item => <button type="button" key={item} onClick={() => useInspiration(item)}>{item}</button>)}</div>
          <div className="inspiration-options">
            <button type="button" onClick={() => { const items = inspirationRows.flat(); useInspiration(items[Math.floor(Math.random() * items.length)].query); }}>给我一个灵感<Icon name="arrow" /></button>
            <span aria-hidden="true">·</span>
            <button type="button" className="inspiration-pause" aria-pressed={paused} onClick={() => setPaused(value => !value)}>{paused ? "继续弹幕" : "暂停弹幕"}</button>
          </div>
        </div>
        <div className="inspiration-field" role="group" aria-label="灵感弹幕，点击搜索相关方向">
          {inspirationRows.map((row, index) => <div className={`inspiration-lane lane-${index + 1}`} key={index}>
            <div className="inspiration-track" style={{ "--drift-duration": `${64 + index * 9}s` } as CSSProperties}>
              {[false, true].map(duplicate => <div className="inspiration-copy" key={String(duplicate)} aria-hidden={duplicate || undefined}>
                {row.map((item, itemIndex) => <button type="button" className={`inspiration-pill${itemIndex === index ? " highlighted" : ""}`} key={item.label} onPointerDown={event => { if (duplicate) event.preventDefault(); }} onClick={() => useInspiration(item.query)} tabIndex={duplicate ? -1 : 0}>{item.label}<Icon name="arrow" /></button>)}
              </div>)}
            </div>
          </div>)}
        </div>
      </section>
      {submitted && <section className="shell inspiration-results" aria-label="示例搜索结果">
        <div className="inspiration-results-heading"><h2>关于「{submitted}」</h2><span role="status">{results.length} 个示例项目</span></div>
        <p className="inspiration-demo-note">先从这些项目寻找灵感，当前展示本地示例结果。</p>
        {results.length ? <div className="project-list">{results.map(project => {
          const presentation = projectPresentation(project.id);
          return <article className="project inspiration-result" key={project.id} style={{ "--repo-bg": presentation.background, "--repo-fg": presentation.foreground } as CSSProperties}>
            <Link className="repo-icon" href={projectDetailHref(project.id)} prefetch={false} aria-label={`查看 ${presentation.displayName} 项目详情`}>{presentation.letter}</Link>
            <div className="project-main"><Link className="project-name" href={projectDetailHref(project.id)} prefetch={false}>{presentation.displayName}<Icon name="arrow" /></Link><p className="inspiration-result-owner">{project.id}</p><p className="inspiration-result-description">{project.description}</p><div className="project-meta"><span>{project.language}</span>{project.topics.map(topic => <span key={topic}>{topic}</span>)}{recommendationCounts[project.id] ? <span className="inspiration-result-recommendations">推荐 {recommendationCounts[project.id]}</span> : null}</div></div>
          </article>;
        })}</div> : <div className="empty inspiration-empty"><div className="empty-icon"><Icon name="search" /></div><h2>还没有找到相关的示例项目</h2><p>换个方向，试试 AI、白板或 Python。</p><button type="button" onClick={() => useInspiration("AI")}>探索 AI 项目</button></div>}
      </section>}
    </main>
    <SiteFooter note="搜索预览 · 示例数据" />
  </>;
}
