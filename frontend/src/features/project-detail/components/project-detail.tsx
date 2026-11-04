"use client";

import Link from "next/link";
import { BrandMark } from "@/components/ui/brand-mark";
import { useEffect, useRef, useState, type CSSProperties } from "react";
import { Icon } from "@/components/ui/icon";
import { HeaderUtilities } from "@/components/ui/header-utilities";
import { SiteFooter } from "@/components/ui/site-footer";
import { AuthMenu } from "@/features/auth/components/auth-menu";
import { useFavorites } from "@/features/favorites/favorites-provider";
import type { ProjectDetailData } from "../data";

function safeAvatarUrl(value: string | null) {
  try {
    const url = new URL(value || "");
    return url.protocol === "https:" && url.hostname === "avatars.githubusercontent.com" ? url.href : undefined;
  } catch {
    return undefined;
  }
}

export function ProjectDetail({ project }: { project: ProjectDetailData }) {
  const [avatarFailed, setAvatarFailed] = useState(false);
  const [message, setMessage] = useState("");
  const toastTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const { saved, toggle } = useFavorites();
  const isSaved = saved.has(project.id);
  const avatar = safeAvatarUrl(project.avatarUrl);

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
          <div className="repo-icon" aria-hidden="true" style={{ "--repo-bg": project.background, "--repo-fg": project.foreground } as CSSProperties}>
            {project.letter}
            {avatar && !avatarFailed && <img src={avatar} alt="" width="48" height="48" referrerPolicy="no-referrer" draggable={false} onError={() => setAvatarFailed(true)} />}
          </div>
          <div><p className="repository-owner">{project.author} /</p><h1 id="repository-title">{project.displayName}</h1></div>
        </div>
        <p className="repository-description">{project.description}</p>
        {!!project.topics.length && <div className="repository-topics" aria-label="项目标签">{project.topics.map(topic => <Link href={`/search?q=${encodeURIComponent(topic)}`} prefetch={false} key={topic}>{topic}</Link>)}</div>}
        <div className="repository-actions">
          <a className="repository-button primary" href={project.github} target="_blank" rel="noopener noreferrer">前往 GitHub<Icon name="arrow" /></a>
          <button type="button" className="repository-button repository-save" aria-label={`${isSaved ? "取消收藏" : "收藏"} ${project.displayName}`} aria-pressed={isSaved} onClick={toggleSaved}><Icon name="bookmark" />{isSaved ? "已收藏" : "收藏项目"}</button>
        </div>
      </section>
      <div className="repository-layout">
        <section className="repository-content" aria-label="项目内容">
          <div>
            <div className="repository-file-heading"><span>README</span><span>{project.readme ? "仓库原文" : "等待同步"}</span></div>
            {project.readme ? <article className="repository-readme">
              <p className="repository-preview-note"><a href={project.readme.sourceUrl} target="_blank" rel="noopener noreferrer">GitHub 原文<Icon name="arrow" /></a> · 同步于 <time dateTime={project.readme.fetchedAt}>{project.readme.fetchedAt.replace("T", " ").slice(0, 16)} UTC</time></p>
              {typeof project.readme.html === "string"
                // Only the Go renderer's sanitized, version-matched HTML is accepted here.
                ? <div dangerouslySetInnerHTML={{ __html: project.readme.html }} />
                : <p role="status">README 内容正在准备中，请稍后刷新，或先阅读 GitHub 原文。</p>}
            </article> : <div className="empty repository-pending"><div className="empty-icon"><Icon name="clock" /></div><h2>README 正在同步</h2><p>同步完成后，这里将展示项目的 README。</p><a className="repository-inline-link" href={`${project.github}#readme`} target="_blank" rel="noopener noreferrer">前往 GitHub 阅读<Icon name="arrow" /></a></div>}
          </div>
          <section className="repository-learning" aria-label="继续了解">
            <h2>继续了解</h2><div className="repository-resource-list">{project.resources.map(resource => <a href={resource.href} target="_blank" rel="noopener noreferrer" key={resource.href} className="repository-resource"><div><span>{resource.label}</span><h3>{resource.title}</h3><p>{resource.description}</p></div><Icon name="arrow" /></a>)}</div>
          </section>
        </section>
      </div>
    </main>
    <SiteFooter />
    <div className={`toast${message ? " show" : ""}`} role="status" aria-atomic="true">{message && <Icon name="check" />}<span>{message}</span></div>
  </>;
}
