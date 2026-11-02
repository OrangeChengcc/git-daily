import type { components } from "@/lib/api/generated";
import type { ProjectPresentation } from "@/features/projects/presentation";

export function isRepositoryPath(owner: string, repo: string): boolean {
  return /^[a-z\d][a-z\d-]{0,38}$/i.test(owner) && /^[\w.-]{1,100}$/.test(repo) && repo !== "." && repo !== "..";
}

type Resource = { title: string; description: string; href: string; label: string };
export type ProjectDetailData = ProjectPresentation & {
  id: string;
  author: string;
  name: string;
  github: string;
  description: string;
  topics: string[];
  readme: components["schemas"]["ProjectDetailResponse"]["readme"];
  summary: components["schemas"]["ProjectDetailResponse"]["summary"];
  resources: Resource[];
};
