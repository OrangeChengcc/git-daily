import type { components } from "@/lib/api/generated";
import type { ProjectPresentation } from "@/features/projects/presentation";

export function isRepositoryPath(owner: string, repo: string): boolean {
  return /^[a-z\d][a-z\d-]{0,38}$/i.test(owner) && /^[\w.-]{1,100}$/.test(repo) && repo !== "." && repo !== "..";
}

export type ProjectDetailData = ProjectPresentation & {
  id: string;
  author: string;
  name: string;
  github: string;
  avatarUrl: string | null;
  description: string;
  topics: string[];
  readmeStatus: components["schemas"]["ProjectDetailResponse"]["readmeStatus"];
  readme: Omit<NonNullable<components["schemas"]["ProjectDetailResponse"]["readme"]>, "content"> | null;
};
