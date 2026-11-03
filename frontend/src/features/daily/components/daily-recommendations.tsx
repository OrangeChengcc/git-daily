"use client";

import Link from "next/link";
import { BrandMark } from "@/components/ui/brand-mark";
import { useEffect, useRef, useState } from "react";
import { Icon } from "@/components/ui/icon";
import { HeaderUtilities } from "@/components/ui/header-utilities";
import { SiteFooter } from "@/components/ui/site-footer";
import { AuthMenu } from "@/features/auth/components/auth-menu";
import { useFavorites } from "@/features/favorites/favorites-provider";
import type { Project } from "@/features/projects/types";
import { DailyProjectCard } from "./daily-project-card";
import { DailyCalendar } from "./daily-calendar";

type CardTransition = { from: number; to: number; direction: "previous" | "next" };

export function DailyRecommendations({ projects, date, today, unavailable, backendUnavailable }: {
  projects: readonly Project[];
  date: string;
  today: string;
  unavailable: boolean;
  backendUnavailable: boolean;
}) {
  const [index, setIndex] = useState(0);
  const [transition, setTransition] = useState<CardTransition | null>(null);
  const transitionLock = useRef(false);
  const transitionTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const toastTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const [message, setMessage] = useState("");
  const { saved, toggle } = useFavorites();
  const isToday = date === today;
  const recommendationTitle = isToday ? "今日推荐" : `${Number(date.slice(5, 7))}月${Number(date.slice(8, 10))}日推荐`;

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

  async function toggleSaved() {
    if (!current || transitionLock.current) return;
    if (!await toggle(current.id)) return;
    setMessage(isSaved ? "已取消收藏" : "已收藏");
    if (toastTimer.current) clearTimeout(toastTimer.current);
    toastTimer.current = setTimeout(() => setMessage(""), 1800);
  }

  return <>
    <header className="header-wrap"><div className="header shell">
      <Link className="brand" href="/daily" prefetch={false} aria-label="GitDaily 首页"><BrandMark /></Link>
      <div className="header-right"><nav className="nav" aria-label="主导航">
        <Link className="nav-button active" href="/daily" aria-current="page">每日推荐</Link>
        <Link className="nav-button" href="/search">搜索</Link>
        <Link className="nav-button" href="/trending">Trending</Link>
        <Link className="nav-button" href="/saved" prefetch={false}>收藏 <span className="saved-count" hidden={!saved.size}>{saved.size}</span></Link>
      </nav><AuthMenu /><HeaderUtilities /></div>
    </div></header>
    <main className="shell daily-page">
      <section className="hero daily-hero fade-in">
        <h1>{recommendationTitle}</h1>
      </section>
      <DailyCalendar date={date} today={today} />
      <div className="daily-layout">
        <section className="daily-recommendations" aria-label={`${date} 项目推荐`}>
          {current ? <>
            <div className={`daily-deck${transition ? ` is-changing direction-${transition.direction}` : ""}`} id="daily-deck" aria-busy={!!transition}>
              {projects.length > 2 && <div className="daily-stack-layer back" aria-hidden="true" />}
              {projects.length > 1 && <div className="daily-stack-layer" aria-hidden="true" />}
              {transition && <DailyProjectCard key={`out-${projects[transition.from].id}`} project={projects[transition.from]} className="daily-card-out" inactive />}
              <DailyProjectCard key={current.id} project={current} className={transition ? "daily-card-in" : undefined} inactive={!!transition} onAnimationEnd={finishTransition} />
            </div>
            <div className="daily-position" role="status" aria-live="polite" aria-atomic="true" aria-label={`第 ${index + 1} 个，共 ${projects.length} 个项目`}><span className="daily-position-current">{String(index + 1).padStart(2, "0")}</span><span className="daily-position-total">/ {String(projects.length).padStart(2, "0")}</span><span className="sr-only"> · {current.displayName}</span></div>
            <div className="daily-controls" role="group" aria-label="推荐卡片操作">
              <div className="daily-control-item"><button type="button" className="daily-control previous" aria-label="上一个项目" aria-controls="daily-deck" disabled={index === 0 || !!transition} onClick={() => move("previous")}><Icon name="chevron" /></button><span>上一个</span></div>
              <div className="daily-control-item"><button type="button" className="daily-control save" aria-label={`${isSaved ? "取消收藏" : "收藏"} ${current.displayName}`} aria-pressed={isSaved} disabled={!!transition} onClick={toggleSaved}><Icon name="bookmark" /></button><span>{isSaved ? "已收藏" : "收藏"}</span></div>
              <div className="daily-control-item"><button type="button" className="daily-control next" aria-label="下一个项目" aria-controls="daily-deck" disabled={index === projects.length - 1 || !!transition} onClick={() => move("next")}><Icon name="chevron" /></button><span>下一个</span></div>
            </div>
          </> : <div className="empty daily-empty"><div className="empty-icon"><Icon name="search" /></div><h2>{backendUnavailable ? "暂时无法加载推荐" : `${isToday ? "今日" : "这一天"}暂无推荐`}</h2><p>{backendUnavailable ? "项目服务暂时无法连接，请稍后重试。" : "暂时没有可推荐的项目，稍后再来看看。"}</p><Link href="/trending" prefetch={false}>查看 Trending</Link></div>}
          {unavailable && !!projects.length && <p className="data-notice daily-notice" role="status">部分 GitHub 数据暂时无法更新，正在显示已保存的数据。</p>}
        </section>
      </div>
    </main>
    <SiteFooter note="每日更新 · 数据来源：GitHub" />
    <div className={`toast${message ? " show" : ""}`} role="status" aria-atomic="true">{message && <Icon name="check" />}<span>{message}</span></div>
  </>;
}
