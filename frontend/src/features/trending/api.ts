import "server-only";
import { apiGet } from "@/lib/api/client";
import type { components } from "@/lib/api/generated";
import { projectPresentation } from "@/features/projects/presentation";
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

type Top100Response = components["schemas"]["Top100Response"];
export type Top100Data = Omit<Top100Response, "projects"> & {
  projects: Top100Project[];
  backendUnavailable: boolean;
};

export async function getTop100(requestedPage: number): Promise<Top100Data> {
  const page = Number.isSafeInteger(requestedPage) ? Math.max(1, Math.min(requestedPage, TOP100_LIMIT / TOP100_PAGE_SIZE)) : 1;
  try {
    const data = await apiGet(`/api/v1/top100?${new URLSearchParams({ page: String(page) })}`) as Top100Response;
    if (!Array.isArray(data.projects) || data.pageSize !== TOP100_PAGE_SIZE ||
        !Number.isSafeInteger(data.total) || data.total < 0 || data.total > TOP100_LIMIT ||
        data.page !== Math.min(page, Math.max(1, Math.ceil(data.total / TOP100_PAGE_SIZE))) ||
        data.projects.length !== Math.min(TOP100_PAGE_SIZE, data.total - (data.page - 1) * TOP100_PAGE_SIZE) ||
        typeof data.unavailable !== "boolean" ||
        (data.total === 0 ? data.snapshotId !== null || data.updatedAt !== null || !data.unavailable :
          !Number.isSafeInteger(data.snapshotId) || data.snapshotId === null || data.snapshotId <= 0 ||
          typeof data.updatedAt !== "string" || Number.isNaN(Date.parse(data.updatedAt))) ||
        !data.projects.every((project, index) => typeof project.id === "string" &&
          typeof project.description === "string" && typeof project.language === "string" &&
          (project.githubName === undefined || typeof project.githubName === "string") &&
          (project.fullName === undefined || typeof project.fullName === "string") &&
          (project.stars === null || (Number.isSafeInteger(project.stars) && project.stars >= 0)) &&
          project.rank === (data.page - 1) * TOP100_PAGE_SIZE + index + 1)) {
      throw new Error("Invalid Top100 API response");
    }
    return {
      ...data,
      projects: data.projects.map((project) => ({ ...project, ...projectPresentation(project.id, project.githubName, project.fullName) })),
      backendUnavailable: false,
    };
  } catch {
    return { projects: [], snapshotId: null, page: 1, pageSize: TOP100_PAGE_SIZE, total: 0, unavailable: true, updatedAt: null, backendUnavailable: true };
  }
}
