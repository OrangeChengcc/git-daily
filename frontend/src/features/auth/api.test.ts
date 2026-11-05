import assert from "node:assert/strict";
import { afterEach, test } from "node:test";
import { ApiError } from "@/lib/api/request";
import { getAuth, githubLoginUrl, logoutSession } from "./api";

const originalFetch = globalThis.fetch;
afterEach(() => { globalThis.fetch = originalFetch; });

test("anonymous auth is valid; incomplete or invalid identities cannot reach the provider", async () => {
  globalThis.fetch = async () => Response.json({ user: null, loginEnabled: false });
  assert.deepEqual(await getAuth(), { user: null, loginEnabled: false });
  for (const payload of [null, {}, { loginEnabled: true },
    { user: { id: "user", githubLogin: "alice", registrationNumber: 0 }, loginEnabled: true }]) {
    globalThis.fetch = async () => Response.json(payload);
    await assert.rejects(getAuth(), (error: unknown) => error instanceof ApiError && error.kind === "invalid_response");
  }
});

test("logout completes with 204 and does not parse a missing response body", async () => {
  globalThis.fetch = async (input, init) => {
    assert.equal(input, "/api/auth/logout");
    assert.equal(init?.method, "POST");
    return new Response(null, { status: 204 });
  };
  assert.equal(await logoutSession(), undefined);
});

test("OAuth navigation preserves return paths containing Unicode and query delimiters", () => {
  const returnTo = "/search?q=搜索&next=/daily#result";
  const url = new URL(githubLoginUrl(returnTo), "https://gitdaily.example");
  assert.equal(url.pathname, "/api/auth/github");
  assert.equal(url.searchParams.get("return_to"), returnTo);
  assert.equal(url.searchParams.size, 1);
  assert.equal(url.hash, "");
});
