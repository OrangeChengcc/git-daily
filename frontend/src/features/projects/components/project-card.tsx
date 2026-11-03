import { useId, useState, type CSSProperties } from "react";
import Link from "next/link";
import { Icon } from "@/components/ui/icon";
import type { Project } from "@/features/projects/types";
import { projectDetailHref } from "@/features/projects/links";

interface ProjectCardProps {
  project: Project;
  now: number;
  saved: boolean;
  onToggleSaved: (id: string) => void;
  growth?: { count: number; label: string };
  rank?: number;
}

const compactNumber = new Intl.NumberFormat("en", { notation: "compact", maximumFractionDigits: 1 });
const dateFormat = new Intl.DateTimeFormat("zh-CN", { timeZone: "Asia/Shanghai", year: "numeric", month: "2-digit", day: "2-digit" });
function dateLabel(value?: string) {
  if (!value || Number.isNaN(Date.parse(value))) return "—";
  return dateFormat.format(new Date(value));
}
function pushAge(value: string | undefined, now: number) {
  const timestamp = Date.parse(value || "");
  if (Number.isNaN(timestamp)) return { label: "—", tone: "stale" as const };

  const elapsed = Math.max(0, now - timestamp);
  const minute = 60 * 1000;
  const hour = 60 * minute;
  const day = 24 * hour;
  const week = 7 * day;
  const month = 30 * day;
  const year = 365 * day;

  if (elapsed < hour) return { label: `${Math.max(1, Math.floor(elapsed / minute))}m`, tone: "fresh" as const };
  if (elapsed < day) return { label: `${Math.floor(elapsed / hour)}h`, tone: "fresh" as const };
  if (elapsed < week) return { label: `${Math.floor(elapsed / day)}d`, tone: "recent" as const };
  if (elapsed < month) return { label: `${Math.floor(elapsed / week)}w`, tone: "recent" as const };
  if (elapsed < year) return { label: `${Math.floor(elapsed / month)}mo`, tone: "stale" as const };
  return { label: `${Math.floor(elapsed / year)}y`, tone: "stale" as const };
}
function safeHttps(value?: string | null, hostname?: string) {
  try {
    const url = new URL(value || "");
    return url.protocol === "https:" && (!hostname || url.hostname === hostname) ? url.href : undefined;
  } catch { return undefined; }
}

export function ProjectCard({ project, now, saved, onToggleSaved, growth, rank }: ProjectCardProps) {
  const [expanded, setExpanded] = useState(false);
  const [avatarFailed, setAvatarFailed] = useState(false);
  const detailId = useId();
  const repositoryPath = project.fullName || project.id;
  const author = project.owner?.login || repositoryPath.split("/")[0];
  const avatar = safeHttps(project.owner?.avatarUrl, "avatars.githubusercontent.com");
  const repositoryURL = safeHttps(project.htmlUrl, "github.com") || `https://github.com/${repositoryPath}`;
  const homepage = safeHttps(project.homepage);
  const age = pushAge(project.pushedAt, now);
  const iconStyle = { "--repo-bg": project.background, "--repo-fg": project.foreground } as CSSProperties;

  return (
    <article className="project-entry">
      <div className="project">
        {rank !== undefined && <span className={`top100-rank${rank <= 3 ? " leading" : ""}`} aria-label={`排名 ${rank}`}>{rank.toString().padStart(2, "0")}</span>}
        <Link className="repo-icon" href={projectDetailHref(repositoryPath)} prefetch={false} aria-label={`查看 ${project.displayName} 项目详情`} style={iconStyle}>
          {project.letter}
          {avatar && !avatarFailed && <img src={avatar} alt="" width="42" height="42" loading="lazy" referrerPolicy="no-referrer" onError={() => setAvatarFailed(true)} />}
        </Link>
        <div className="project-main">
          <Link className="project-name" href={projectDetailHref(repositoryPath)} prefetch={false} aria-label={`查看 ${project.displayName} 项目详情`}>
            {project.displayName}<Icon name="arrow" />
          </Link>
          <p className="project-description">{project.description}</p>
        </div>
        <div className="project-stats">
          <span className="project-language">{project.dataAvailable ? project.language : ""}</span>
          <span className="stars" aria-label={project.stars === null ? "Star 数据不可用" : `${project.stars.toLocaleString("en-US")} Star`} title={project.stars === null ? "数据不可用" : `${project.stars.toLocaleString("en-US")} Star`}>
            <Icon name="star" />{project.stars === null ? "—" : compactNumber.format(project.stars)}
          </span>
          {growth ? <span className="push-age recent project-growth" title={`${growth.label} ${growth.count.toLocaleString("en-US")} Star`} aria-label={`${growth.label} ${growth.count.toLocaleString("en-US")} Star`}>
            <Icon name="star" />+{compactNumber.format(growth.count)}
          </span> : <span className={`push-age ${age.tone}`} title={project.pushedAt ? `最近推送于 ${dateLabel(project.pushedAt)}` : "推送时间不可用"} aria-label={project.pushedAt ? `最近推送于 ${dateLabel(project.pushedAt)}` : "推送时间不可用"}>
            <Icon name="clock" />{age.label}
          </span>}
        </div>
        <button type="button" className="detail-toggle" aria-label={`${expanded ? "收起" : "展开"} ${project.displayName} 详情`} aria-expanded={expanded} aria-controls={detailId} onClick={() => setExpanded(!expanded)}><Icon name="chevron" /></button>
        <button type="button" className="bookmark" data-save={project.id} aria-label={`${saved ? "取消收藏" : "收藏"} ${project.displayName}`} aria-pressed={saved} onClick={() => onToggleSaved(project.id)}><Icon name="bookmark" /></button>
      </div>
      <section className="project-details" id={detailId} aria-label={`${project.displayName} 详情`} hidden={!expanded}>
        {project.dataAvailable ? <>
          <p className="detail-description">{project.githubDescription || "暂无项目描述"}</p>
          <dl className="detail-grid">
            <div><dt>作者</dt><dd><a href={`https://github.com/${encodeURIComponent(author)}`} target="_blank" rel="noopener noreferrer">{author}</a></dd></div>
            <div><dt>语言</dt><dd>{project.language}</dd></div>
            <div><dt>许可证</dt><dd>{project.license || "未标明"}</dd></div>
            <div><dt>订阅人数</dt><dd>{project.subscribersCount?.toLocaleString("en-US") ?? "—"}</dd></div>
            <div><dt>Fork</dt><dd>{project.forks?.toLocaleString("en-US") ?? "—"}</dd></div>
            <div><dt>创建</dt><dd>{dateLabel(project.createdAt)}</dd></div>
            <div><dt>最近推送</dt><dd>{dateLabel(project.pushedAt)}</dd></div>
            <div><dt>未关闭 Issue / PR</dt><dd>{project.openIssues?.toLocaleString("en-US") ?? "—"}</dd></div>
          </dl>
          {!!project.topics?.length && <div className="detail-topics">{project.topics.map(topic => <span className="topic" key={topic}>{topic}</span>)}</div>}
          <div className="detail-links"><a href={repositoryURL} target="_blank" rel="noopener noreferrer">GitHub</a>{homepage && <a href={homepage} target="_blank" rel="noopener noreferrer">官网</a>}{project.archived && <span>已归档</span>}<span className="detail-updated">更新于 {dateLabel(project.updatedAt)}</span></div>
        </> : <p className="detail-description">GitHub 数据暂时无法获取，请稍后刷新。</p>}
      </section>
    </article>
  );
}
