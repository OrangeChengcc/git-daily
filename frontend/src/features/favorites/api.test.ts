import assert from "node:assert/strict";
import { afterEach, test } from "node:test";
import { ApiError } from "@/lib/api/request";
import { addFavorite, FavoritesError, getFavoriteProjects, getFavorites, removeFavorite, syncFavorites } from "./api";

const originalFetch = globalThis.fetch;
afterEach(() => { globalThis.fetch = originalFetch; });

test("favorite project details use the private endpoint and retain catalog presentation", async () => {
  globalThis.fetch = async (input) => {
    assert.equal(input, "/api/v1/me/favorites/projects");
    return Response.json({ projects: [{ id: "old/name", githubName: "renamed", description: "saved", language: "Go", stars: 42 }] });
  };
  const projects = await getFavoriteProjects();
  assert.equal(projects[0].id, "old/name");
  assert.equal(projects[0].displayName, "renamed");
  globalThis.fetch = async () => Response.json({ projects: [] });
  assert.deepEqual(await getFavoriteProjects(), []);
});

test("malformed favorite project details cannot replace the catalog", async () => {
  for (const payload of [null, {}, { projects: [null] }, { projects: [{ id: 123 }] }]) {
    globalThis.fetch = async () => Response.json(payload);
    await assert.rejects(getFavoriteProjects(), (error: unknown) => error instanceof ApiError && error.kind === "invalid_response");
  }
});

test("stored and synchronized favorites preserve backend order and accept empty lists", async () => {
  const calls: [unknown, string | undefined][] = [];
  globalThis.fetch = async (input, init) => {
    calls.push([input, init?.method]);
    return Response.json({ projectIds: calls.length === 1 ? ["b/two", "a/one"] : [] });
  };
  assert.deepEqual(await getFavorites(), ["b/two", "a/one"]);
  assert.deepEqual(await syncFavorites(), []);
  assert.deepEqual(calls, [["/api/v1/me/favorites", "GET"], ["/api/v1/me/favorites/sync", "POST"]]);
});

test("invalid favorite lists are rejected before replacing shared state", async () => {
  for (const payload of [null, {}, { projectIds: "owner/repo" }, { projectIds: ["owner/repo", null] }]) {
    globalThis.fetch = async () => Response.json(payload);
    await assert.rejects(getFavorites(), (error: unknown) => error instanceof ApiError && error.kind === "invalid_response");
  }
});

test("favorite writes send the project ID with PUT/DELETE and accept 204", async () => {
  const methods: (string | undefined)[] = [];
  globalThis.fetch = async (input, init) => {
    assert.equal(input, "/api/v1/me/favorites");
    assert.equal(new Headers(init?.headers).get("Content-Type"), "application/json");
    assert.deepEqual(JSON.parse(String(init?.body)), { projectId: "owner/repo" });
    methods.push(init?.method);
    return new Response(null, { status: 204 });
  };
  await addFavorite("owner/repo");
  await removeFavorite("owner/repo");
  assert.deepEqual(methods, ["PUT", "DELETE"]);
});

test("read authorization and write permission failures expose business reasons", async () => {
  globalThis.fetch = async () => Response.json({ error: "private upstream text" }, { status: 409 });
  for (const read of [getFavorites, syncFavorites]) {
    await assert.rejects(read(), (error: unknown) => error instanceof FavoritesError && error.reason === "reauthorization_required");
  }
  globalThis.fetch = async () => new Response(null, { status: 403 });
  for (const write of [addFavorite, removeFavorite]) {
    await assert.rejects(write("owner/repo"), (error: unknown) => error instanceof FavoritesError && error.reason === "permission_denied");
  }
});

test("outages remain transport failures instead of becoming authorization failures", async () => {
  globalThis.fetch = async () => new Response(null, { status: 503 });
  await assert.rejects(syncFavorites(), (error: unknown) => error instanceof ApiError && error.status === 503);
});
