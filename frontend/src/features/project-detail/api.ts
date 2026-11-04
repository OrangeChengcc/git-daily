import "server-only";
import { cache } from "react";
import { apiGet, ApiError } from "@/lib/api/client";
import type { components } from "@/lib/api/generated";
import { projectPresentation } from "@/features/projects/presentation";
import { isRepositoryPath, type ProjectDetailData } from "./data";

// Metadata and the page share one request during a server render.
export const getProjectDetail = cache(async (owner: string, repo: string): Promise<ProjectDetailData | null> => {
  if (!isRepositoryPath(owner, repo)) return null;
  let data: components["schemas"]["ProjectDetailResponse"];
  try {
    data = await apiGet(`/api/v1/projects/${encodeURIComponent(owner)}/${encodeURIComponent(repo)}`) as typeof data;
  } catch (error) {
    if (error instanceof ApiError && error.status === 404) return null;
    throw error;
  }
  const project = data.project;
  const [author, name] = (project.fullName || project.id).split("/");
  const github = `https://github.com/${encodeURIComponent(author)}/${encodeURIComponent(name)}`;
  return {
    ...projectPresentation(project.id, project.githubName, project.fullName),
    id: project.id, author, name, github, avatarUrl: project.owner?.avatarUrl || null,
    description: project.description || project.githubDescription || "这个项目暂未提供介绍。",
    topics: project.topics,
    // Keep Markdown on the server; the client only needs the pre-rendered HTML.
    readme: data.readme ? {
      html: data.readme.html, sourceUrl: data.readme.sourceUrl, commitSha: data.readme.commitSha,
      contentHash: data.readme.contentHash, fetchedAt: data.readme.fetchedAt,
    } : null,
    resources: [
      { title: "仓库 README", description: "查看维护者提供的完整说明。", href: data.readme?.sourceUrl || `${github}#readme`, label: "项目指南" },
      { title: "Issues 与问题交流", description: "查看已知问题与项目讨论。", href: `${github}/issues`, label: "社区交流" },
    ],
  };
});
