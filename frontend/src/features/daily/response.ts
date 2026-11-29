import type { components } from "@/lib/api/generated";
import { isValidProject, withProjectPresentation } from "@/features/projects/response";
import type { Project } from "@/features/projects/types";

export type DailyPageData = {
  date: string;
  today: string;
  startDate: string;
  projects: Project[];
  unavailable: boolean;
  backendUnavailable: boolean;
};

function validDate(value: unknown): value is string {
  if (typeof value !== "string" || !/^\d{4}-\d{2}-\d{2}$/.test(value)) return false;
  const date = new Date(`${value}T12:00:00Z`);
  return Number.isFinite(date.getTime()) && date.toISOString().slice(0, 10) === value;
}

export function parseDailyResponse(value: unknown): DailyPageData {
  if (!value || typeof value !== "object") throw new Error("Invalid daily response");
  const data = value as components["schemas"]["DailyResponse"];
  if (!validDate(data.date) || !validDate(data.today) || !validDate(data.startDate) ||
      data.date < data.startDate || data.date > data.today || typeof data.unavailable !== "boolean" ||
      !Array.isArray(data.projects) || !data.projects.every(project =>
        isValidProject(project) && project.id.length > 0 &&
        typeof project.dataAvailable === "boolean" && typeof project.archived === "boolean" &&
        typeof project.disabled === "boolean") ||
      new Set(data.projects.map(project => project.id)).size !== data.projects.length) {
    throw new Error("Invalid daily response");
  }
  return {
    date: data.date,
    today: data.today,
    startDate: data.startDate,
    // The backend publishes the membership and order, including historical
    // projects whose metadata is now archived or temporarily unavailable.
    projects: withProjectPresentation(data.projects),
    unavailable: data.unavailable,
    backendUnavailable: false,
  };
}
