import type { components } from "@/lib/api/generated";
import { invalidResponseError } from "@/lib/api/request";
import { projectPresentation } from "./presentation";
import type { Project } from "./types";

export type RawProject = components["schemas"]["Project"];

// Shared contract for every endpoint that returns project entries. Fields the
// backend guarantees are omitted; feature modules add their own business checks.
export function isValidProject(value: unknown): value is RawProject {
  if (!value || typeof value !== "object") return false;
  const project = value as RawProject;
  return typeof project.id === "string" &&
    typeof project.description === "string" &&
    typeof project.language === "string" &&
    (project.stars === null || (Number.isSafeInteger(project.stars) && project.stars >= 0)) &&
    (project.githubName === undefined || typeof project.githubName === "string") &&
    (project.fullName === undefined || typeof project.fullName === "string") &&
    (project.topics === undefined || (Array.isArray(project.topics) &&
      project.topics.every((topic) => typeof topic === "string")));
}

export function withProjectPresentation(projects: readonly RawProject[]): Project[] {
  return projects.map((project) => ({ ...project, ...projectPresentation(project.id, project.githubName, project.fullName) }));
}

export function parseProjects(value: unknown): Project[] {
  if (!Array.isArray(value) || !value.every((project) => isValidProject(project))) {
    throw invalidResponseError();
  }
  return withProjectPresentation(value);
}
