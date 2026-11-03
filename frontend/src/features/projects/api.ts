import "server-only";
import { apiGet } from "@/lib/api/client";
import { projectPresentation } from "./presentation";
import type { Project, ProjectsResponse } from "./types";

export async function getProjects(): Promise<{
  projects: Project[];
  tags: string[];
  categories: string[];
  unavailable: boolean;
  backendUnavailable: boolean;
}> {
  try {
    const data = await apiGet("/api/v1/projects") as ProjectsResponse;
    if (!Array.isArray(data.projects) || !Array.isArray(data.tags) ||
        !data.tags.every((tag) => typeof tag === "string") || !Array.isArray(data.categories) ||
        !data.categories.every((category) => typeof category === "string") ||
        typeof data.unavailable !== "boolean" ||
        !data.projects.every((project) => typeof project.id === "string" &&
          (project.githubName === undefined || typeof project.githubName === "string") &&
          (project.fullName === undefined || typeof project.fullName === "string") &&
          typeof project.description === "string" &&
          Array.isArray(project.tags) && project.tags.every((tag) => typeof tag === "string") &&
          typeof project.category === "string" && typeof project.language === "string" &&
          (project.stars === null || typeof project.stars === "number"))) {
      throw new Error("Invalid project API response");
    }
    return {
      projects: data.projects.map((project) => ({ ...project, ...projectPresentation(project.id, project.githubName, project.fullName) })),
      tags: data.tags,
      categories: data.categories,
      unavailable: data.unavailable,
      backendUnavailable: false,
    };
  } catch {
    return { projects: [], tags: [], categories: [], unavailable: true, backendUnavailable: true };
  }
}
