import "server-only";

export class ApiError extends Error {
  constructor(public readonly status: number) { super("Project API unavailable"); }
}

export async function apiGet(path: string): Promise<unknown> {
  const baseURL = process.env.API_BASE_URL || "http://127.0.0.1:8080";
  const response = await fetch(new URL(path, baseURL), {
    cache: "no-store",
    signal: AbortSignal.timeout(5000),
  });
  if (!response.ok) throw new ApiError(response.status);
  return response.json();
}
