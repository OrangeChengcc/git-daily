"use client";

import Link from "next/link";
import { useEffect, useId, useMemo, useRef, useState, type CSSProperties, type KeyboardEvent } from "react";
import { Icon } from "@/components/ui/icon";
import { ThemeToggle } from "@/components/ui/theme-toggle";
import { SiteFooter } from "@/components/ui/site-footer";
import { AuthMenu } from "@/features/auth/components/auth-menu";
import { usePersistentValue } from "@/hooks/use-persistent-value";
import { projectDetailHref } from "@/features/projects/links";
import type { ProjectDetailData } from "../data";

const tabs = [{ id: "readme", label: "README" }, { id: "resources", label: "学习资料" }] as const;
type Tab = typeof tabs[number]["id"];

export function ProjectDetail({ project }: { project: ProjectDetailData }) {
  const [tab, setTab] = useState<Tab>("readme");
  const [message, setMessage] = useState("");
  const [copied, setCopied] = useState(false);
  const toastTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const copyTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const tabListRef = useRef<HTMLDivElement>(null);
  const tabId = useId();
  const [savedSnapshot, writeSaved] = usePersistentValue("gitdaily-saved", "[]");
  const saved = useMemo(() => {
    try {
      const ids: unknown = JSON.parse(savedSnapshot ?? "[]");
      return new Set<string>(Array.isArray(ids) ? ids.filter((id): id is string => typeof id === "string") : []);
    } catch { return new Set<string>(); }
  }, [savedSnapshot]);
  const isSaved = saved.has(project.id);

  useEffect(() => () => {
    if (toastTimer.current) clearTimeout(toastTimer.current);
    if (copyTimer.current) clearTimeout(copyTimer.current);
  }, []);

  function notify(text: string) {
    setMessage(text);
    if (toastTimer.current) clearTimeout(toastTimer.current);
    toastTimer.current = setTimeout(() => setMessage(""), 2000);
  }

  function toggleSaved() {
    const next = new Set(saved);
    if (isSaved) next.delete(project.id); else next.add(project.id);
    const persisted = writeSaved(JSON.stringify([...next]));
    notify(persisted ? (isSaved ? "已取消收藏" : "已收藏") : "收藏仅本次浏览有效");
  }

  async function copyCommand() {
    try {
      await navigator.clipboard.writeText(project.cloneCommand);
      setCopied(true);
      if (copyTimer.current) clearTimeout(copyTimer.current);
      copyTimer.current = setTimeout(() => setCopied(false), 2000);
    } catch { notify("暂时无法复制，请选中命令手动复制。"); }
  }

  function changeTabByKey(event: KeyboardEvent<HTMLButtonElement>) {
    let next: Tab;
    if (event.key === "ArrowRight" || event.key === "ArrowLeft") next = tab === "readme" ? "resources" : "readme";
    else if (event.key === "Home") next = "readme";
    else if (event.key === "End") next = "resources";
    else return;
    event.preventDefault();
    setTab(next);
    tabListRef.current?.querySelector<HTMLButtonElement>(`[data-tab="${next}"]`)?.focus();
  }

  return <>
    <header className="header-wrap"><div className="header shell">
      <Link className="brand" href="/" prefetch={false} aria-label="GitDaily 首页">GitDaily</Link>
      <div className="header-right"><nav className="nav" aria-label="主导航">
        <Link className="nav-button" href="/" prefetch={false}>发现</Link>
        <Link className="nav-button" href="/search" prefetch={false}>搜索</Link>
        <Link className="nav-button" href="/daily" prefetch={false}>每日推荐</Link>
        <Link className="nav-button" href="/trending" prefetch={false}>Trending</Link>
        <Link className="nav-button" href="/?view=saved" prefetch={false}>收藏 <span className="saved-count" hidden={!saved.size}>{saved.size}</span></Link>
      </nav><AuthMenu /><ThemeToggle /></div>
    </div></header>
    <main className="shell repository-page">
      <nav className="repository-breadcrumb" aria-label="面包屑"><Link href="/" prefetch={false}><Icon name="chevron" />发现</Link><span aria-hidden="true">/</span><span>{project.author}</span><span aria-hidden="true">/</span><span aria-current="page">{project.name}</span></nav>
      <section className="repository-summary fade-in" aria-labelledby="repository-title">
        <div className="repository-identity">
          <div className="repo-icon" aria-hidden="true" style={{ "--repo-bg": project.background, "--repo-fg": project.foreground } as CSSProperties}>{project.letter}</div>
          <div><p className="repository-owner">{project.author} /</p><h1 id="repository-title">{project.displayName}</h1></div>
        </div>
        <p className="repository-description">{project.description}</p>
        {!!project.topics.length && <div className="repository-topics" aria-label="项目标签">{project.topics.map(topic => <Link href={`/search?q=${encodeURIComponent(topic)}`} prefetch={false} key={topic}>{topic}</Link>)}</div>}
        <div className="repository-actions"><a className="repository-button primary" href={project.github} target="_blank" rel="noopener noreferrer">前往 GitHub<Icon name="arrow" /></a><button type="button" className="repository-button repository-save" aria-label={`${isSaved ? "取消收藏" : "收藏"} ${project.displayName}`} aria-pressed={isSaved} onClick={toggleSaved}><Icon name="bookmark" />{isSaved ? "已收藏" : "收藏项目"}</button></div>
      </section>
      <div className="repository-layout">
        <section className="repository-content" aria-label="项目内容">
          <div className="repository-tabs" role="tablist" aria-label="项目详情" ref={tabListRef}>{tabs.map(item => <button key={item.id} type="button" role="tab" id={`${tabId}-${item.id}`} aria-selected={tab === item.id} aria-controls={`${tabId}-panel-${item.id}`} tabIndex={tab === item.id ? 0 : -1} data-tab={item.id} onClick={() => setTab(item.id)} onKeyDown={changeTabByKey}>{item.label}</button>)}</div>
          <div role="tabpanel" id={`${tabId}-panel-readme`} aria-labelledby={`${tabId}-readme`} hidden={tab !== "readme"} tabIndex={0}>
            <div className="repository-file-heading"><span>README.md</span><span>内容预览</span></div>
            {project.readme ? <article className="repository-readme">
              <p className="repository-preview-note">以下为项目介绍摘要，完整 README 请查看 <a href={`${project.github}#readme`} target="_blank" rel="noopener noreferrer">GitHub 原文<Icon name="arrow" /></a></p>
              <section id="overview"><h2>项目简介</h2><p>{project.readme.overview}</p></section>
              <section id="features"><h2>你可以用它做什么</h2><ul>{project.readme.features.map(feature => <li key={feature}>{feature}</li>)}</ul></section>
              <section id="getting-started"><h2>开始探索</h2><p>先阅读项目文档，或获取源码了解项目结构。</p><div className="repository-code"><div><span>获取源码</span><button type="button" onClick={copyCommand} aria-label="复制获取源码命令">{copied && <Icon name="check" />}{copied ? "已复制" : "复制"}</button></div><pre><code>{project.cloneCommand}</code></pre></div><p className="repository-code-note">安装环境与运行步骤以项目官方说明为准。</p></section>
              <section id="next-steps"><h2>接下来</h2><p>从一个小功能开始试用，再根据需要阅读文档、查看示例，或参与社区交流。</p><button type="button" className="repository-inline-link" onClick={() => { setTab("resources"); tabListRef.current?.querySelector<HTMLButtonElement>('[data-tab="resources"]')?.focus(); }}>查看学习资料<Icon name="arrow" /></button></section>
            </article> : <div className="empty repository-pending"><div className="empty-icon"><Icon name="clock" /></div><h2>项目内容正在准备中</h2><p>这里将展示 README 与相关学习资料。<br />现在可以先到 GitHub 了解这个项目。</p><a className="repository-inline-link" href={`${project.github}#readme`} target="_blank" rel="noopener noreferrer">阅读 README<Icon name="arrow" /></a></div>}
          </div>
          <div role="tabpanel" id={`${tabId}-panel-resources`} aria-labelledby={`${tabId}-resources`} hidden={tab !== "resources"} tabIndex={0} className="repository-learning">
            <h2>从这里开始了解项目</h2><p>先读官方说明，再动手尝试，遇到问题时去社区看看。</p>
            <div className="repository-resource-list">{project.resources.map(resource => <a href={resource.href} target="_blank" rel="noopener noreferrer" key={resource.href} className="repository-resource"><div><span>{resource.label}</span><h3>{resource.title}</h3><p>{resource.description}</p></div><Icon name="arrow" /></a>)}</div>
          </div>
        </section>
        <aside className="repository-sidebar" aria-label="项目资料">
          <section className="repository-aside-card"><h2>关于项目</h2><dl><div><dt>作者</dt><dd><a href={`https://github.com/${project.author}`} target="_blank" rel="noopener noreferrer">{project.author}<Icon name="arrow" /></a></dd></div><div><dt>主要语言</dt><dd>{project.language ?? "暂未提供"}</dd></div><div><dt>内容</dt><dd>{project.readme ? "示例项目" : "待补充"}</dd></div></dl>{project.readme?.homepage && <a className="repository-homepage" href={project.readme.homepage} target="_blank" rel="noopener noreferrer">项目官网<Icon name="arrow" /></a>}</section>
          {project.readme && tab === "readme" && <nav className="repository-aside-card repository-toc" aria-label="README 目录"><h2>本页目录</h2><a href="#overview">项目简介</a><a href="#features">你可以用它做什么</a><a href="#getting-started">开始探索</a><a href="#next-steps">接下来</a></nav>}
          {!!project.related.length && <section className="repository-aside-card repository-related"><h2>也许你还喜欢</h2>{project.related.map(item => <Link href={projectDetailHref(item.id)} prefetch={false} key={item.id}><span>{item.id.split("/")[1]}</span><span>{item.topics.slice(0, 2).join(" · ")}</span></Link>)}</section>}
        </aside>
      </div>
    </main>
    <SiteFooter note="项目详情预览 · 示例内容" />
    <div className={`toast${message ? " show" : ""}`} role="status" aria-atomic="true">{message && <Icon name="check" />}<span>{message}</span></div>
  </>;
}
