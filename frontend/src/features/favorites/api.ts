import { browserJson, browserRequest } from "@/lib/api/browser";
import type { components } from "@/lib/api/generated";
import { ApiError } from "@/lib/api/request";
import { projectPresentation } from "@/features/projects/presentation";
import type { Project } from "@/features/projects/types";

type FavoritesResponse = components["schemas"]["FavoritesResponse"];
type FavoriteMutation = components["schemas"]["FavoriteMutation"];
type FavoriteProjectsResponse = components["schemas"]["FavoriteProjectsResponse"];
type FavoritesErrorReason = "reauthorization_required" | "permission_denied";

export class FavoritesError extends Error {
  constructor(public readonly reason: FavoritesErrorReason) {
    super(`Favorites unavailable (${reason})`);
    this.name = "FavoritesError";
  }
}

async function loadFavorites(sync: boolean, signal?: AbortSignal): Promise<string[]> {
  let data: FavoritesResponse;
  try {
    data = await browserJson<FavoritesResponse>(sync ? "/api/v1/me/favorites/sync" : "/api/v1/me/favorites", {
      method: sync ? "POST" : "GET", timeoutMs: 15000, signal,
    });
  } catch (error) {
    if (error instanceof ApiError && error.kind === "http" && error.status === 409) {
      throw new FavoritesError("reauthorization_required");
    }
    throw error;
  }
  if (!data || !Array.isArray(data.projectIds) || !data.projectIds.every((id) => typeof id === "string")) {
    throw new ApiError(200, undefined, 0, "invalid_response");
  }
  return data.projectIds;
}

export function getFavorites(signal?: AbortSignal): Promise<string[]> {
  return loadFavorites(false, signal);
}

export function syncFavorites(signal?: AbortSignal): Promise<string[]> {
  return loadFavorites(true, signal);
}

export async function getFavoriteProjects(signal?: AbortSignal): Promise<Project[]> {
  const data = await browserJson<FavoriteProjectsResponse>("/api/v1/me/favorites/projects", { signal });
  if (!data || !Array.isArray(data.projects) || !data.projects.every((project) =>
    project && typeof project.id === "string" && typeof project.description === "string" &&
    typeof project.language === "string" && (project.stars === null || typeof project.stars === "number"))) {
    throw new ApiError(200, undefined, 0, "invalid_response");
  }
  return data.projects.map((project) => ({
    ...project, ...projectPresentation(project.id, project.githubName, project.fullName),
  }));
}

async function mutateFavorite(projectId: string, method: "PUT" | "DELETE", signal?: AbortSignal): Promise<void> {
  const body: FavoriteMutation = { projectId };
  try {
    await browserRequest("/api/v1/me/favorites", {
      method, headers: { "Content-Type": "application/json" }, body: JSON.stringify(body), signal,
    });
  } catch (error) {
    if (error instanceof ApiError && error.kind === "http" && error.status === 403) {
      throw new FavoritesError("permission_denied");
    }
    throw error;
  }
}

export function addFavorite(projectId: string, signal?: AbortSignal): Promise<void> {
  return mutateFavorite(projectId, "PUT", signal);
}

export function removeFavorite(projectId: string, signal?: AbortSignal): Promise<void> {
  return mutateFavorite(projectId, "DELETE", signal);
}
