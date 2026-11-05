import "server-only";
import { requestJson } from "./request";
export { ApiError } from "./request";

export async function apiGet(path: string): Promise<unknown> {
  const baseURL = process.env.API_BASE_URL || "http://127.0.0.1:8080";
  return requestJson(new URL(path, baseURL), { timeoutMs: 5000 });
}
