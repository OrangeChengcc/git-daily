"use client";

import Link from "next/link";
import { BrandMark } from "@/components/ui/brand-mark";
import { useEffect, useId, useRef, useState, type CSSProperties, type KeyboardEvent } from "react";
import { Icon } from "@/components/ui/icon";
import { HeaderUtilities } from "@/components/ui/header-utilities";
import { SiteFooter } from "@/components/ui/site-footer";
import { AuthMenu } from "@/features/auth/components/auth-menu";
import { useFavorites } from "@/features/favorites/favorites-provider";
import { useRecommendations } from "@/features/recommendations/recommendations-provider";
import { ReadmeMarkdown } from "./readme-markdown";
import type { ProjectDetailData } from "../data";

const tabs = [{ id: "readme", label: "README" }, { id: "summary", label: "AI总结" }] as const;
type Tab = typeof tabs[number]["id"];

export function ProjectDetail({ project }: { project: ProjectDetailData }) {
  const [tab, setTab] = useState<Tab>("readme");
  const [message, setMessage] = useState("");
  const toastTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const tabListRef = useRef<HTMLDivElement>(null);
  const tabId = useId();
  const recommendationInfoId = useId();
  const { saved, toggle } = useFavorites();
  const { counts, recommended, toggle: toggleRecommendation } = useRecommendations();
  const isSaved = saved.has(project.id);
  const isRecommended = recommended.has(project.id);
  const recommendationCount = counts[project.id] || 0;

  useEffect(() => () => {
    if (toastTimer.current) clearTimeout(toastTimer.current);
  }, []);

  function notify(text: string) {
    setMessage(text);
    if (toastTimer.current) clearTimeout(toastTimer.current);
    toastTimer.current = setTimeout(() => setMessage(""), 2000);
  }

  async function toggleSaved() {
    if (!await toggle(project.id)) return;
    notify(isSaved ? "已取消收藏" : "已收藏");
  }

  function recommendProject() {
    const next = toggleRecommendation(project.id);
    notify(next ? "已推荐该项目" : "已取消推荐");
  }

  function changeTabByKey(event: KeyboardEvent<HTMLButtonElement>) {
    let next: Tab;
    if (event.key === "ArrowRight" || event.key === "ArrowLeft") next = tab === "readme" ? "summary" : "readme";
    else if (event.key === "Home") next = "readme";
    else if (event.key === "End") next = "summary";
    else return;
    event.preventDefault();
    setTab(next);
    tabListRef.current?.querySelector<HTMLButtonElement>(`[data-tab="${next}"]`)?.focus();
  }

  return <>
    <header className="header-wrap"><div className="header shell">
      <Link className="brand" href="/daily" prefetch={false} aria-label="GitDaily 首页"><BrandMark /></Link>
      <div className="header-right"><nav className="nav" aria-label="主导航">
        <Link className="nav-button" href="/daily" prefetch={false}>每日推荐</Link>
        <Link className="nav-button" href="/search" prefetch={false}>搜索</Link>
        <Link className="nav-button" href="/trending" prefetch={false}>Trending</Link>
        <Link className="nav-button" href="/saved" prefetch={false}>收藏 <span className="saved-count" hidden={!saved.size}>{saved.size}</span></Link>
      </nav><AuthMenu /><HeaderUtilities /></div>
    </div></header>
    <main className="shell repository-page">
      <section className="repository-summary fade-in" aria-labelledby="repository-title">
        <div className="repository-identity">
          <Link className="repository-back" href="/daily" prefetch={false} aria-label="返回每日推荐"><Icon name="arrow-left" /></Link>
          <div className="repo-icon" aria-hidden="true" style={{ "--repo-bg": project.background, "--repo-fg": project.foreground } as CSSProperties}>{project.letter}</div>
          <div><p className="repository-owner">{project.author} /</p><h1 id="repository-title">{project.displayName}</h1></div>
        </div>
        <p className="repository-description">{project.description}</p>
        {!!project.topics.length && <div className="repository-topics" aria-label="项目标签">{project.topics.map(topic => <Link href={`/search?q=${encodeURIComponent(topic)}`} prefetch={false} key={topic}>{topic}</Link>)}</div>}
        <div className="repository-actions">
          <a className="repository-button primary" href={project.github} target="_blank" rel="noopener noreferrer">前往 GitHub<Icon name="arrow" /></a>
          <button type="button" className="repository-button repository-save" aria-label={`${isSaved ? "取消收藏" : "收藏"} ${project.displayName}`} aria-pressed={isSaved} onClick={toggleSaved}><Icon name="bookmark" />{isSaved ? "已收藏" : "收藏项目"}</button>
          <div className="repository-recommend-group" data-recommended={isRecommended}>
            <button type="button" className="repository-button repository-recommend" aria-label={`${isRecommended ? "取消推荐" : "推荐"} ${project.displayName}`} aria-pressed={isRecommended} onClick={recommendProject}><Icon name="star" />{isRecommended ? "已推荐" : "推荐该项目"}{recommendationCount > 0 && <span className="recommendation-count">{recommendationCount}</span>}</button>
            <span className="recommendation-help">
              <button type="button" className="recommendation-info" aria-label="推荐排序说明" aria-describedby={recommendationInfoId}><Icon name="exclamation" /></button>
              <span className="recommendation-tooltip" id={recommendationInfoId} role="tooltip">你的推荐会让项目排名更靠前哦！</span>
            </span>
          </div>
        </div>
      </section>
      <div className="repository-layout">
        <section className="repository-content" aria-label="项目内容">
          <div className="repository-tabs" role="tablist" aria-label="项目详情" ref={tabListRef}>{tabs.map(item => <button key={item.id} type="button" role="tab" id={`${tabId}-${item.id}`} aria-selected={tab === item.id} aria-controls={`${tabId}-panel-${item.id}`} tabIndex={tab === item.id ? 0 : -1} data-tab={item.id} onClick={() => setTab(item.id)} onKeyDown={changeTabByKey}>{item.label}</button>)}</div>
          <div role="tabpanel" id={`${tabId}-panel-readme`} aria-labelledby={`${tabId}-readme`} hidden={tab !== "readme"} tabIndex={0}>
            <div className="repository-file-heading"><span>README</span><span>{project.readme ? "仓库原文" : "等待同步"}</span></div>
            {project.readme ? <article className="repository-readme">
              <p className="repository-preview-note"><a href={project.readme.sourceUrl} target="_blank" rel="noopener noreferrer">GitHub 原文<Icon name="arrow" /></a> · 同步于 <time dateTime={project.readme.fetchedAt}>{project.readme.fetchedAt.replace("T", " ").slice(0, 16)} UTC</time></p>
              <ReadmeMarkdown content={project.readme.content} sourceUrl={project.readme.sourceUrl} />
            </article> : <div className="empty repository-pending"><div className="empty-icon"><Icon name="clock" /></div><h2>README 正在同步</h2><p>同步完成后，这里将展示项目的 README。</p><a className="repository-inline-link" href={`${project.github}#readme`} target="_blank" rel="noopener noreferrer">前往 GitHub 阅读<Icon name="arrow" /></a></div>}
          </div>
          <div role="tabpanel" id={`${tabId}-panel-summary`} aria-labelledby={`${tabId}-summary`} hidden={tab !== "summary"} tabIndex={0} className="repository-learning repository-ai-summary">
            <h2>AI 总结</h2>
            {project.summary?.status === "ready" && project.summary.text
              ? <p className="repository-summary-text">{project.summary.text}</p>
              : <p role="status">{project.summary?.status === "failed" ? "AI 总结暂时生成失败，后台将自动重试。" : project.summary?.status === "processing" ? "AI 总结正在生成中，请稍后查看。" : "AI 总结尚未生成，可先阅读 README。"}</p>}
            <h3>继续了解</h3><div className="repository-resource-list">{project.resources.map(resource => <a href={resource.href} target="_blank" rel="noopener noreferrer" key={resource.href} className="repository-resource"><div><span>{resource.label}</span><h3>{resource.title}</h3><p>{resource.description}</p></div><Icon name="arrow" /></a>)}</div>
          </div>
        </section>
      </div>
    </main>
    <SiteFooter />
    <div className={`toast${message ? " show" : ""}`} role="status" aria-atomic="true">{message && <Icon name="check" />}<span>{message}</span></div>
  </>;
}
