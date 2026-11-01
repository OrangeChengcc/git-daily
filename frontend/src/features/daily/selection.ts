import type { Project } from "@/features/projects/types";

const DAILY_LIMIT = 20;

export function dailyDate(now: Date): string {
  return new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Shanghai", year: "numeric", month: "2-digit", day: "2-digit" }).format(now);
}

function dailyScore(date: string, id: string): number {
  let hash = 2166136261;
  for (const character of `${date}:${id}`) hash = Math.imul(hash ^ character.codePointAt(0)!, 16777619) >>> 0;
  // Mix the bits so repositories with similar names do not cluster together.
  hash = Math.imul(hash ^ (hash >>> 16), 0x85ebca6b);
  hash = Math.imul(hash ^ (hash >>> 13), 0xc2b2ae35);
  return (hash ^ (hash >>> 16)) >>> 0;
}

// A date-based order stays stable across refreshes and metadata/Star updates.
export function selectDailyProjects(projects: readonly Project[], date: string): Project[] {
  return projects
    .filter(project => project.dataAvailable && !project.archived && !project.disabled)
    .map(project => ({ project, score: dailyScore(date, project.id) }))
    .sort((a, b) => a.score - b.score || a.project.id.localeCompare(b.project.id))
    .slice(0, DAILY_LIMIT)
    .map(({ project }) => project);
}
