import { useState, type CSSProperties } from "react";
import Link from "next/link";
import { Icon } from "@/components/ui/icon";
import type { Project } from "@/features/projects/types";
import { projectDetailHref, safeHttps } from "@/features/projects/links";

const compactNumber = new Intl.NumberFormat("en", { notation: "compact", maximumFractionDigits: 1 });

export function DailyProjectCard({ project, className, inactive = false, onAnimationEnd }: {
  project: Project;
  className?: string;
  inactive?: boolean;
  onAnimationEnd?: () => void;
}) {
  const [avatarFailed, setAvatarFailed] = useState(false);
  const path = project.fullName || project.id;
  const repositoryURL = safeHttps(project.htmlUrl, "github.com") || `https://github.com/${path}`;
  const homepage = safeHttps(project.homepage);
  const summary = project.description.trim();
  const githubDescription = project.githubDescription?.trim();
  let avatar: string | undefined;
  try {
    const url = new URL(project.owner?.avatarUrl || "");
    if (url.protocol === "https:" && url.hostname === "avatars.githubusercontent.com") avatar = url.href;
  } catch { /* Show the project's initials if an avatar is unavailable. */ }

  return <article
    className={`daily-card${className ? ` ${className}` : ""}`}
    style={{ "--repo-bg": project.background, "--repo-fg": project.foreground } as CSSProperties}
    aria-hidden={inactive || undefined}
    inert={inactive}
    onAnimationEnd={event => { if (event.target === event.currentTarget) onAnimationEnd?.(); }}
  >
    <div className="daily-card-top">
      <Link className="repo-icon" href={projectDetailHref(path)} prefetch={false} aria-label={`查看 ${project.displayName} 项目详情`}>
        {project.letter}
        {avatar && !avatarFailed && <img src={avatar} alt="" width="42" height="42" referrerPolicy="no-referrer" draggable={false} onError={() => setAvatarFailed(true)} />}
      </Link>
    </div>
    <h2 className="daily-card-title"><a href={repositoryURL} target="_blank" rel="noopener noreferrer" aria-label={`在 GitHub 打开 ${project.displayName}`}>{project.displayName}</a></h2>
    <p className="daily-summary" title={summary || undefined}>{summary || "暂无项目简介"}</p>
    {githubDescription && githubDescription !== summary && <p className="daily-description">{githubDescription}</p>}
    <div className="daily-topics" aria-label="项目标签">
      {(project.disabled || project.archived || !project.dataAvailable) && <span>{project.disabled ? "已禁用" : project.archived ? "已归档" : "资料暂不可用"}</span>}
      {(project.topics || []).slice(0, 3).map(topic => <span key={topic} title={topic}>{topic}</span>)}
    </div>
    <div className="daily-card-bottom">
      <div className="daily-stats">
        <span>{project.language}</span>
        <span aria-label={project.stars === null ? "Star 数据不可用" : `${project.stars.toLocaleString()} Star`}><Icon name="star" />{project.stars === null ? "—" : compactNumber.format(project.stars)}</span>
      </div>
      {homepage && <a href={homepage} target="_blank" rel="noopener noreferrer" aria-label={`访问 ${project.displayName} 官网`}>官网<Icon name="arrow" /></a>}
    </div>
  </article>;
}
