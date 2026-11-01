import "server-only";
import { apiGet } from "@/lib/api/client";
import type { components } from "@/lib/api/generated";
import { projectPresentation } from "@/features/projects/presentation";
import type { Project } from "@/features/projects/types";
import type { Period } from "./data";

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
