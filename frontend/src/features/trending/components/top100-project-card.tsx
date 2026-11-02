import type { CSSProperties } from "react";
import { Icon } from "@/components/ui/icon";
import { projectPresentation } from "@/features/projects/presentation";
import type { Top100Project } from "../top100-data";

const compactNumber = new Intl.NumberFormat("en", { notation: "compact", maximumFractionDigits: 1 });

export function Top100ProjectCard({ project, saved, onToggleSaved }: {
  project: Top100Project;
  saved: boolean;
  onToggleSaved: (id: string) => void;
}) {
  const presentation = projectPresentation(project.id);
  const href = `https://github.com/${project.fullName}`;
  const iconStyle = { "--repo-bg": presentation.background, "--repo-fg": presentation.foreground } as CSSProperties;

  return <article className="project-entry" aria-label={`第 ${project.rank} 名，${project.fullName}`}>
    <div className="project top100-project">
      <span className={`top100-rank${project.rank <= 3 ? " leading" : ""}`} aria-label={`排名 ${project.rank}`}>{project.rank.toString().padStart(2, "0")}</span>
      <a className="repo-icon" href={href} target="_blank" rel="noopener noreferrer" aria-label={`在 GitHub 查看 ${project.name}`} style={iconStyle}>{presentation.letter}</a>
      <div className="project-main">
        <a className="project-name" href={href} title={project.fullName} target="_blank" rel="noopener noreferrer">{project.name}<Icon name="arrow" /></a>
        <p className="project-description">{project.description}</p>
      </div>
      <div className="project-stats">
        <span className="project-language">{project.language}</span>
        <span className="stars" title={`演示数据：${project.stars.toLocaleString("en-US")} Star`} aria-label={`演示数据：${project.stars.toLocaleString("en-US")} Star`}><Icon name="star" />{compactNumber.format(project.stars)}</span>
      </div>
      <button type="button" className="bookmark" data-save={project.id} aria-label={`${saved ? "取消收藏" : "收藏"} ${project.name}`} aria-pressed={saved} onClick={() => onToggleSaved(project.id)}><Icon name="bookmark" /></button>
    </div>
  </article>;
}
