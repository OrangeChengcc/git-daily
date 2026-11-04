import type { Project } from "@/features/projects/types";

export const TOP100_LIMIT = 100;
export const TOP100_PAGE_SIZE = 20;

export type Top100Project = Project & { rank: number };

export function parseTop100Page(value: string | null): number {
  if (!value || !/^\d+$/.test(value)) return 1;
  return Math.max(1, Math.min(Number(value), TOP100_LIMIT / TOP100_PAGE_SIZE));
}
