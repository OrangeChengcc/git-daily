import type { components } from "@/lib/api/generated";
import { parseProjects } from "@/features/projects/response";
import type { Project } from "@/features/projects/types";
import type { Period } from "./data";
import { TOP100_LIMIT, TOP100_PAGE_SIZE, type Top100Project } from "./top100-data";

type TrendingResponse = components["schemas"]["TrendingResponse"];
type Top100Response = components["schemas"]["Top100Response"];

export type TrendingItem = Project & { growth: number; calculatedAt: string };
export type TrendingData = Omit<TrendingResponse, "projects"> & {
  projects: TrendingItem[];
  backendUnavailable: boolean;
};

export type Top100Data = Omit<Top100Response, "projects"> & {
  projects: Top100Project[];
  backendUnavailable: boolean;
};

function validTimestamp(value: unknown): value is string {
  return typeof value === "string" && !Number.isNaN(Date.parse(value));
}

export function parseTrendingResponse(value: unknown, period: Period): TrendingData {
  const data = value as TrendingResponse;
  const projects = parseProjects(data?.projects) as TrendingItem[];
  const validGrowth = (project: TrendingItem) => Number.isSafeInteger(project.growth) && project.growth >= 0;
  const validCalculatedAt = (project: TrendingItem) => validTimestamp(project.calculatedAt);
  if (data.period !== period || data.page !== 1 || data.pageSize !== 15 || projects.length > 15 ||
      !Number.isSafeInteger(data.total) || data.total !== projects.length ||
      typeof data.unavailable !== "boolean" ||
      (data.updatedAt !== null && !validTimestamp(data.updatedAt)) ||
      !projects.every((project) => validGrowth(project) && validCalculatedAt(project))) {
    throw new Error("Invalid trending API response");
  }
  return { ...data, projects, backendUnavailable: false };
}

export function parseTop100Response(value: unknown, requestedPage: number): Top100Data {
  const data = value as Top100Response;
  const projects = parseProjects(data?.projects) as Top100Project[];
  if (!Number.isSafeInteger(data.total) || data.total < 0 || data.total > TOP100_LIMIT ||
      typeof data.unavailable !== "boolean" || data.pageSize !== TOP100_PAGE_SIZE ||
      (data.total === 0 ? data.updatedAt !== null || !data.unavailable : !validTimestamp(data.updatedAt))) {
    throw new Error("Invalid Top100 API response");
  }
  const page = Math.min(requestedPage, Math.max(1, Math.ceil(data.total / TOP100_PAGE_SIZE)));
  if (data.page !== page ||
      projects.length !== Math.min(TOP100_PAGE_SIZE, data.total - (page - 1) * TOP100_PAGE_SIZE) ||
      !projects.every((project, index) => project.rank === (page - 1) * TOP100_PAGE_SIZE + index + 1)) {
    throw new Error("Invalid Top100 API response");
  }
  return { ...data, projects, backendUnavailable: false };
}
