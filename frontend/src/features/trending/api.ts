import "server-only";
import { apiGet } from "@/lib/api/client";
import type { components } from "@/lib/api/generated";
import { projectPresentation } from "@/features/projects/presentation";
import { getProjects } from "@/features/projects/api";
import type { Project } from "@/features/projects/types";
import type { Period } from "./data";
import { TOP100_LIMIT, TOP100_PAGE_SIZE, type Top100Project } from "./top100-data";

type TrendingResponse = components["schemas"]["TrendingResponse"];
export type TrendingItem = Project & { growth: number; calculatedAt: string };
export type TrendingData = Omit<TrendingResponse, "projects"> & {
  projects: TrendingItem[];
  backendUnavailable: boolean;
};

export async function getTrending(period: Period): Promise<TrendingData> {
  try {
    const params = new URLSearchParams({ period });
    const data = await apiGet(`/api/v1/trending?${params}`) as TrendingResponse;
    if (data.period !== period || !Array.isArray(data.projects) ||
        data.page !== 1 || data.pageSize !== 15 || data.projects.length > 15 ||
        !Number.isSafeInteger(data.total) || data.total !== data.projects.length || typeof data.unavailable !== "boolean" ||
        (data.updatedAt !== null && (typeof data.updatedAt !== "string" || Number.isNaN(Date.parse(data.updatedAt)))) ||
        !data.projects.every((project) => typeof project.id === "string" &&
          typeof project.description === "string" && typeof project.language === "string" &&
          (project.stars === null || (Number.isSafeInteger(project.stars) && project.stars >= 0)) &&
          Number.isSafeInteger(project.growth) && project.growth >= 0 &&
          typeof project.calculatedAt === "string" && !Number.isNaN(Date.parse(project.calculatedAt)))) {
      throw new Error("Invalid trending API response");
    }
    return {
      ...data,
      projects: data.projects.map((project) => ({ ...project, ...projectPresentation(project.id, project.githubName, project.fullName) })),
      backendUnavailable: false,
    };
  } catch {
    return { projects: [], period, page: 1, pageSize: 15, total: 0, unavailable: true, updatedAt: null, backendUnavailable: true };
  }
}

export type Top100Data = {
  projects: Top100Project[];
  page: number;
  pageSize: number;
  total: number;
  unavailable: boolean;
  backendUnavailable: boolean;
};

export async function getTop100(requestedPage: number): Promise<Top100Data> {
  const data = await getProjects();
  const ranked = data.projects
    .filter((project) => project.dataAvailable && project.stars !== null)
    .sort((left, right) => {
      if (right.stars !== left.stars) return (right.stars ?? 0) - (left.stars ?? 0);
      return left.id.localeCompare(right.id);
    })
    .slice(0, TOP100_LIMIT);
  const totalPages = Math.max(1, Math.ceil(ranked.length / TOP100_PAGE_SIZE));
  const page = Math.min(Math.max(1, requestedPage), totalPages);
  const start = (page - 1) * TOP100_PAGE_SIZE;

  return {
    projects: ranked.slice(start, start + TOP100_PAGE_SIZE).map((project, index) => ({
      ...project,
      rank: start + index + 1,
    })),
    page,
    pageSize: TOP100_PAGE_SIZE,
    total: ranked.length,
    unavailable: data.unavailable,
    backendUnavailable: data.backendUnavailable,
  };
}
