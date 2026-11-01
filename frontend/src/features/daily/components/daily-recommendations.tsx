"use client";

import Link from "next/link";
import { useEffect, useMemo, useRef, useState } from "react";
import { Icon } from "@/components/ui/icon";
import { ThemeToggle } from "@/components/ui/theme-toggle";
import { SiteFooter } from "@/components/ui/site-footer";
import { AuthMenu } from "@/features/auth/components/auth-menu";
import { usePersistentValue } from "@/hooks/use-persistent-value";
import type { Project } from "@/features/projects/types";
import { DailyProjectCard } from "./daily-project-card";

type CardTransition = { from: number; to: number; direction: "previous" | "next" };

export function DailyRecommendations({ projects, date, unavailable, backendUnavailable }: {
  projects: readonly Project[];
  date: string;
  unavailable: boolean;
  backendUnavailable: boolean;
}) {
  const [index, setIndex] = useState(0);
  const [transition, setTransition] = useState<CardTransition | null>(null);
  const transitionLock = useRef(false);
  const transitionTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const toastTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const [message, setMessage] = useState("");
  const [savedSnapshot, writeSaved] = usePersistentValue("gitdaily-saved", "[]");
  const saved = useMemo(() => {
    try {
      const ids: unknown = JSON.parse(savedSnapshot ?? "[]");
      return new Set<string>(Array.isArray(ids) ? ids.filter((id): id is string => typeof id === "string") : []);
    } catch { return new Set<string>(); }
  }, [savedSnapshot]);

  useEffect(() => () => {
    if (transitionTimer.current) clearTimeout(transitionTimer.current);
    if (toastTimer.current) clearTimeout(toastTimer.current);
  }, []);

  function finishTransition() {
    if (transitionTimer.current) clearTimeout(transitionTimer.current);
    setTransition(null);
    transitionLock.current = false;
  }

  function move(direction: "previous" | "next") {
    if (transitionLock.current) return;
    const to = index + (direction === "next" ? 1 : -1);
    if (to < 0 || to >= projects.length) return;
    setIndex(to);
    if (matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    transitionLock.current = true;
    setTransition({ from: index, to, direction });
    // Also release the controls when a tab is hidden or animation events are lost.
    transitionTimer.current = setTimeout(finishTransition, 800);
  }

  const current = projects[index];
  const isSaved = current ? saved.has(current.id) : false;

  function toggleSaved() {
    if (!current || transitionLock.current) return;
    const next = new Set(saved);
    if (next.has(current.id)) next.delete(current.id); else next.add(current.id);
    const persisted = writeSaved(JSON.stringify([...next]));
    setMessage(persisted ? (isSaved ? "已取消收藏" : "已收藏") : "收藏仅本次浏览有效");
    if (toastTimer.current) clearTimeout(toastTimer.current);
    toastTimer.current = setTimeout(() => setMessage(""), 1800);
  }

  return <>
    <header className="header-wrap"><div className="header shell">
      <Link className="brand" href="/" prefetch={false} aria-label="GitDaily 首页">GitDaily</Link>
      <div className="header-right"><nav className="nav" aria-label="主导航">
        <Link className="nav-button" href="/" prefetch={false}>发现</Link>
        <Link className="nav-button" href="/search">搜索</Link>
        <Link className="nav-button active" href="/daily" aria-current="page">每日推荐</Link>
        <Link className="nav-button" href="/trending">Trending</Link>
        <Link className="nav-button" href="/?view=saved" prefetch={false}>收藏 <span className="saved-count" hidden={!saved.size}>{saved.size}</span></Link>
      </nav><AuthMenu /><ThemeToggle /></div>
    </div></header>
    <main className="shell daily-page">
      <section className="hero daily-hero fade-in">
        <h1>每日推荐</h1>
        <p>{projects.length ? `今天，发现 ${projects.length} 个值得关注的开源项目。` : "每天一点灵感，发现值得关注的开源项目。"}</p>
      </section>
      <section className="daily-recommendations" aria-label="今日项目推荐">
        <div className="daily-meta"><time dateTime={date}>{date.replaceAll("-", ".")}</time>{!!projects.length && <span className="daily-position" role="status" aria-live="polite" aria-atomic="true" aria-label={`第 ${index + 1} 个，共 ${projects.length} 个项目`}>{String(index + 1).padStart(2, "0")} <span>/ {String(projects.length).padStart(2, "0")}</span><span className="sr-only"> · {current?.displayName}</span></span>}</div>
        {current ? <>
          <div className={`daily-deck${transition ? ` is-changing direction-${transition.direction}` : ""}`} id="daily-deck" aria-busy={!!transition}>
            {projects.length > 2 && <div className="daily-stack-layer back" aria-hidden="true" />}
            {projects.length > 1 && <div className="daily-stack-layer" aria-hidden="true" />}
            {transition && <DailyProjectCard key={`out-${projects[transition.from].id}`} project={projects[transition.from]} className="daily-card-out" inactive />}
            <DailyProjectCard key={current.id} project={current} className={transition ? "daily-card-in" : undefined} inactive={!!transition} onAnimationEnd={finishTransition} />
          </div>
          <div className="daily-controls" role="group" aria-label="推荐卡片操作">
            <div className="daily-control-item"><button type="button" className="daily-control previous" aria-label="上一个项目" aria-controls="daily-deck" disabled={index === 0 || !!transition} onClick={() => move("previous")}><Icon name="chevron" /></button><span>上一个</span></div>
            <div className="daily-control-item"><button type="button" className="daily-control save" aria-label={`${isSaved ? "取消收藏" : "收藏"} ${current.displayName}`} aria-pressed={isSaved} disabled={!!transition} onClick={toggleSaved}><Icon name="bookmark" /></button><span>{isSaved ? "已收藏" : "收藏"}</span></div>
            <div className="daily-control-item"><button type="button" className="daily-control next" aria-label="下一个项目" aria-controls="daily-deck" disabled={index === projects.length - 1 || !!transition} onClick={() => move("next")}><Icon name="chevron" /></button><span>下一个</span></div>
          </div>
          <p className="daily-caption">{index === projects.length - 1 ? "今天的推荐已看完，喜欢的项目记得收藏。" : "遇到喜欢的项目，收藏后慢慢探索。"}</p>
        </> : <div className="empty daily-empty"><div className="empty-icon"><Icon name="search" /></div><h2>{backendUnavailable ? "暂时无法加载推荐" : "今日暂无推荐"}</h2><p>{backendUnavailable ? "项目服务暂时无法连接，请稍后重试。" : "暂时没有可推荐的项目，稍后再来看看。"}</p><Link href="/" prefetch={false}>返回发现</Link></div>}
        {unavailable && !!projects.length && <p className="data-notice daily-notice" role="status">部分 GitHub 数据暂时无法更新，正在显示已保存的数据。</p>}
      </section>
    </main>
    <SiteFooter note="每日更新 · 数据来源：GitHub" />
    <div className={`toast${message ? " show" : ""}`} role="status" aria-atomic="true">{message && <Icon name="check" />}<span>{message}</span></div>
  </>;
}
