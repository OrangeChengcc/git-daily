import assert from "node:assert/strict";
import { afterEach, test } from "node:test";
import { ApiError } from "@/lib/api/request";
import { getSearchInspirations, searchProjects } from "./api";

const originalFetch = globalThis.fetch;
afterEach(() => { globalThis.fetch = originalFetch; });

test("search encodes user input and preserves real empty and degraded results", async () => {
  const query = "AI & RAG/中文";
  globalThis.fetch = async (input) => {
    const url = new URL(String(input), "https://gitdaily.example");
    assert.equal(url.pathname, "/api/v1/search");
    assert.equal(url.searchParams.get("q"), query);
    return Response.json({ query, projects: [], mode: "keyword", degraded: true });
  };
  const data = await searchProjects(query, new AbortController().signal);
  assert.deepEqual(data.projects, []);
  assert.equal(data.degraded, true);
});

test("search and suggestions retain their separate deadlines", async (t) => {
  const deadlines: number[] = [];
  t.mock.method(AbortSignal, "timeout", (milliseconds: number) => {
    deadlines.push(milliseconds);
    return new AbortController().signal;
  });
  globalThis.fetch = async (input) => String(input).includes("inspirations")
    ? Response.json({ items: [] }) : Response.json({ query: "AI", projects: [], mode: "hybrid", degraded: false });
  const signal = new AbortController().signal;
  await searchProjects("AI", signal);
  await getSearchInspirations(signal);
  assert.deepEqual(deadlines, [12000, 5000]);
});

test("malformed search results fail validation while invalid suggestions are filtered", async () => {
  const signal = new AbortController().signal;
  globalThis.fetch = async () => Response.json({ query: "AI", projects: [null], mode: "hybrid", degraded: false });
  await assert.rejects(searchProjects("AI", signal), (error: unknown) => error instanceof ApiError && error.kind === "invalid_response");
  globalThis.fetch = async () => Response.json({ items: [null, { id: 1, label: "AI", query: "AI", highlighted: false }] });
  assert.deepEqual(await getSearchInspirations(signal), [{ id: 1, label: "AI", query: "AI", highlighted: false }]);
});

test("a superseded search is cancellable without issuing a second request", async () => {
  const controller = new AbortController();
  globalThis.fetch = async (_input, init) => new Promise<Response>((_resolve, reject) => {
    init?.signal?.addEventListener("abort", () => reject(init.signal?.reason), { once: true });
  });
  const pending = searchProjects("old query", controller.signal);
  controller.abort();
  await assert.rejects(pending, (error: unknown) => error instanceof ApiError && error.kind === "aborted");
});
