import assert from "node:assert/strict";
import { afterEach, test } from "node:test";
import { ApiError } from "@/lib/api/request";
import { getSiteRepository } from "./api";

const originalFetch = globalThis.fetch;
afterEach(() => { globalThis.fetch = originalFetch; });
const snapshot = { repository: "OrangeChengcc/git-daily", stars: 0, unavailable: true, updatedAt: "2026-11-05T00:00:00Z" };

test("a stale repository snapshot preserves zero stars and its unavailable flag", async () => {
  globalThis.fetch = async () => Response.json(snapshot);
  assert.deepEqual(await getSiteRepository(), snapshot);
});

test("wrong repositories and malformed totals are rejected before updating the header", async () => {
  for (const payload of [null, {}, { ...snapshot, repository: "other/repo" },
    { ...snapshot, stars: -1 }, { ...snapshot, stars: 1.5 }, { ...snapshot, unavailable: "true" }]) {
    globalThis.fetch = async () => Response.json(payload);
    await assert.rejects(getSiteRepository(), (error: unknown) => error instanceof ApiError && error.kind === "invalid_response");
  }
});

test("repository requests remain cancellable when their provider unmounts", async () => {
  const controller = new AbortController();
  globalThis.fetch = async (_input, init) => new Promise<Response>((_resolve, reject) => {
    init?.signal?.addEventListener("abort", () => reject(init.signal?.reason), { once: true });
  });
  const pending = getSiteRepository(controller.signal);
  controller.abort();
  await assert.rejects(pending, (error: unknown) => error instanceof ApiError && error.kind === "aborted");
});
