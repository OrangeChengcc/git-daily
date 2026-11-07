"use client";

import Link from "next/link";
import { SiteHeader } from "@/components/layout/site-header";
import { useSearchParams } from "next/navigation";
import { Suspense, useEffect, useRef, useState, type CSSProperties, type FormEvent, type PointerEvent } from "react";
import { Icon } from "@/components/ui/icon";
import { SiteFooter } from "@/components/ui/site-footer";
import { useFavorites } from "@/features/favorites/favorites-provider";
import { ProjectCard } from "@/features/projects/components/project-card";
import { projectPresentation } from "@/features/projects/presentation";
import type { Project } from "@/features/projects/types";
import { inspirationPositions } from "../data";
import { useProjectSearch, useSearchInspirations } from "../use-project-search";

// Only URL synchronization waits for router state; the search form renders immediately.
function SearchQuerySync({ onChange }: { onChange: (query: string) => void }) {
  const params = useSearchParams();
  const submitted = (params.get("q") ?? "").trim().slice(0, 120);
  useEffect(() => { onChange(submitted); }, [submitted, onChange]);
  return null;
}

export function InspirationSearch() {
  const [submitted, setSubmitted] = useState("");
  const [gathering, setGathering] = useState(false);
  const inspirations = useSearchInspirations();
  const [query, setQuery] = useState(submitted);
  const inputRef = useRef<HTMLInputElement>(null);
  const inspirationFieldRef = useRef<HTMLDivElement>(null);
  const avoidanceFrame = useRef<number | null>(null);
  const pointerPosition = useRef<{ x: number; y: number } | null>(null);
  const gatherTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const { saved, toggle } = useFavorites();
  const [now, setNow] = useState(() => Date.now());
  const { loading, data, error, retry } = useProjectSearch(submitted);
  const results = data?.projects ?? [];
  const projectCards = results.map((project): Project => ({
    ...project,
    ...projectPresentation(project.id, project.githubName, project.fullName),
  }));
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 60_000);
    return () => window.clearInterval(timer);
  }, []);

  useEffect(() => () => {
    if (avoidanceFrame.current !== null) cancelAnimationFrame(avoidanceFrame.current);
    if (gatherTimer.current) clearTimeout(gatherTimer.current);
  }, []);

  async function toggleSaved(id: string) {
    await toggle(id);
  }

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

  function search(value: string, gather = true) {
    const next = value.trim().slice(0, 120);
    setQuery(next);
    if (gatherTimer.current) {
      clearTimeout(gatherTimer.current);
      gatherTimer.current = null;
    }
    if (gather && next && !matchMedia("(prefers-reduced-motion: reduce)").matches) {
      resetInspirationAvoidance();
      setGathering(true);
      gatherTimer.current = setTimeout(() => {
        gatherTimer.current = null;
        setGathering(false);
        commitSearch(next);
      }, 520);
      return;
    }
    setGathering(false);
    commitSearch(next);
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    search(query);
  }

  function useInspiration(value: string) {
    search(value);
    inputRef.current?.focus({ preventScroll: true });
  }

  function resetInspirationAvoidance() {
    pointerPosition.current = null;
    if (avoidanceFrame.current !== null) cancelAnimationFrame(avoidanceFrame.current);
    avoidanceFrame.current = null;
    inspirationFieldRef.current?.querySelectorAll<HTMLElement>(".inspiration-float").forEach((item) => {
      item.style.setProperty("--avoid-x", "0px");
      item.style.setProperty("--avoid-y", "0px");
    });
  }

  function moveInspirationAvoidance(event: PointerEvent<HTMLDivElement>) {
    if (event.pointerType !== "mouse") return;
    pointerPosition.current = { x: event.clientX, y: event.clientY };
    if (avoidanceFrame.current !== null) return;
    avoidanceFrame.current = requestAnimationFrame(() => {
      avoidanceFrame.current = null;
      const pointer = pointerPosition.current;
      if (!pointer) return;
      const radius = 170;
      inspirationFieldRef.current?.querySelectorAll<HTMLElement>(".inspiration-float").forEach((item) => {
        const bounds = item.getBoundingClientRect();
        const deltaX = bounds.left + bounds.width / 2 - pointer.x;
        const deltaY = bounds.top + bounds.height / 2 - pointer.y;
        const distance = Math.hypot(deltaX, deltaY);
        if (distance === 0 || distance >= radius) {
          item.style.setProperty("--avoid-x", "0px");
          item.style.setProperty("--avoid-y", "0px");
          return;
        }
        const strength = (1 - distance / radius) ** 2;
        const offset = 28 * strength;
        item.style.setProperty("--avoid-x", `${deltaX / distance * offset}px`);
        item.style.setProperty("--avoid-y", `${deltaY / distance * offset}px`);
      });
    });
  }

  return <>
    <Suspense fallback={null}><SearchQuerySync onChange={setSubmitted} /></Suspense>
    <SiteHeader active="search" prefetch={false} />
    <main className={`inspiration-page${submitted ? " has-results" : ""}${gathering ? " is-gathering" : ""}`}>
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
        <div ref={inspirationFieldRef} className="inspiration-field" role="group" aria-label="灵感墙，点击词条搜索相关项目" onPointerMove={moveInspirationAvoidance} onPointerLeave={resetInspirationAvoidance}>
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
        {!loading && !error && data?.degraded && <p className="inspiration-demo-note" role="status">语义搜索暂时不可用，当前展示关键词匹配结果。</p>}
        {loading ? <p role="status">正在寻找相关的开源项目…</p> : error ? <div className="empty inspiration-empty"><p role="alert">{error}</p><button type="button" onClick={() => retry()}>重新搜索</button></div> : <>
        {projectCards.length ? <div className="project-list search-project-list">{projectCards.map(project => <ProjectCard key={project.id} project={project} now={now} saved={saved.has(project.id)} onToggleSaved={toggleSaved} />)}</div> : <div className="empty inspiration-empty"><div className="empty-icon"><Icon name="search" /></div><h2>还没有找到相关项目</h2><p>换个关键词，或更具体地描述你想完成的事情。</p><button type="button" onClick={() => useInspiration("AI")}>探索 AI 项目</button></div>}
        </>}
      </section>}
    </main>
    <SiteFooter />
  </>;
}
