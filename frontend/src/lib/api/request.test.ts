import assert from "node:assert/strict";
import { afterEach, test } from "node:test";
import { browserJson, browserRequest } from "./browser";
import { ApiError, request, requestJson } from "./request";

const originalFetch = globalThis.fetch;
afterEach(() => { globalThis.fetch = originalFetch; });

test("browser requests keep cookies, JSON bodies, and caller headers on the website origin", async () => {
  globalThis.fetch = async (input, init) => {
    assert.equal(input, "/api/v1/me/favorites");
    assert.equal(init?.credentials, "same-origin");
    assert.equal(init?.cache, "no-store");
    assert.equal(init?.method, "PUT");
    assert.equal(new Headers(init?.headers).get("Content-Type"), "application/json");
    assert.equal(init?.body, '{"projectId":"owner/repo"}');
    return new Response(null, { status: 204 });
  };
  const response = await browserRequest("/api/v1/me/favorites", {
    method: "PUT", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ projectId: "owner/repo" }),
  });
  assert.equal(response.status, 204);
});

test("browser client rejects external destinations before sending a request", () => {
  globalThis.fetch = async () => { assert.fail("must not send a request"); };
  for (const path of ["https://example.com/api/me", "//example.com/api/me", "/api/\\example.com"]) {
    assert.throws(() => browserRequest(path), /same-origin/);
  }
});

test("shared JSON parsing preserves false, zero, and null", async () => {
  const payload = { starred: false, stars: 0, user: null };
  globalThis.fetch = async () => Response.json(payload);
  assert.deepEqual(await browserJson("/api/auth/me"), payload);
});

test("HTTP failures keep status and business code without exposing upstream text", async () => {
  globalThis.fetch = async () => Response.json({ code: "login_required", error: "private details" }, { status: 401 });
  await assert.rejects(browserJson("/api/auth/me"), (error: unknown) => {
    assert.ok(error instanceof ApiError);
    assert.equal(error.status, 401);
    assert.equal(error.kind, "http");
    assert.equal(error.code, "login_required");
    assert.ok(!error.message.includes("private details"));
    return true;
  });
});

test("non-JSON gateway errors retain their HTTP status", async () => {
  globalThis.fetch = async () => new Response("<html>Gateway unavailable</html>", { status: 502 });
  await assert.rejects(requestJson("/api/stats"), (error: unknown) => {
    assert.ok(error instanceof ApiError);
    assert.equal(error.kind, "http");
    assert.equal(error.status, 502);
    return true;
  });
});

test("rate limits support seconds, HTTP dates, and a fallback cooldown", async () => {
  const futureDate = new Date(Date.now() + 120_000).toUTCString();
  for (const [header, expected] of [["120", 120], [futureDate, 120], ["invalid", 60], ["-1", 60], [null, 60]] as const) {
    globalThis.fetch = async () => new Response(null, {
      status: 429, headers: header === null ? undefined : { "Retry-After": header },
    });
    await assert.rejects(request("/api/stats"), (error: unknown) => {
      assert.ok(error instanceof ApiError);
      assert.ok(Math.abs(error.retryAfter - expected) <= (header === futureDate ? 1 : 0));
      return true;
    });
  }
});

test("malformed successful JSON is distinct from an HTTP failure", async () => {
  globalThis.fetch = async () => new Response("invalid JSON", { status: 200 });
  await assert.rejects(requestJson("/api/stats"), (error: unknown) => {
    assert.ok(error instanceof ApiError);
    assert.equal(error.status, 200);
    assert.equal(error.kind, "invalid_response");
    return true;
  });
});

test("204 writes succeed without attempting JSON parsing", async () => {
  globalThis.fetch = async () => new Response(null, { status: 204 });
  assert.equal((await browserRequest("/api/auth/logout", { method: "POST" })).status, 204);
  await assert.rejects(browserJson("/api/auth/logout"), (error: unknown) => error instanceof ApiError && error.kind === "invalid_response");
});

test("failed mutations are not automatically retried", async () => {
  let requests = 0;
  globalThis.fetch = async () => { requests++; throw new TypeError("connection lost"); };
  await assert.rejects(browserRequest("/api/stats/visits", { method: "POST" }), (error: unknown) => {
    assert.ok(error instanceof ApiError);
    assert.equal(error.status, 0);
    assert.equal(error.kind, "network");
    return true;
  });
  assert.equal(requests, 1);
});

test("an already-cancelled request does not reach fetch", async () => {
  globalThis.fetch = async () => { assert.fail("must not send a cancelled request"); };
  const controller = new AbortController();
  controller.abort("account changed");
  await assert.rejects(browserRequest("/api/auth/me", { signal: controller.signal }),
    (error: unknown) => error instanceof ApiError && error.kind === "aborted" && error.name === "AbortError");
});

test("caller cancellation and the configured timeout remain independent", async (t) => {
  const timeoutController = new AbortController();
  t.mock.method(AbortSignal, "timeout", (milliseconds: number) => {
    assert.equal(milliseconds, 15000);
    return timeoutController.signal;
  });
  const caller = new AbortController();
  globalThis.fetch = async (_input, init) => new Promise<Response>((_resolve, reject) => {
    init?.signal?.addEventListener("abort", () => reject(init.signal?.reason), { once: true });
  });
  const pending = browserJson("/api/v1/me/favorites/sync", { signal: caller.signal, timeoutMs: 15000 });
  timeoutController.abort(new DOMException("Deadline exceeded", "TimeoutError"));
  await assert.rejects(pending, (error: unknown) => error instanceof ApiError && error.kind === "timeout");
  assert.equal(caller.signal.aborted, false);
});

test("a caller can cancel a request while it is in flight", async () => {
  const caller = new AbortController();
  globalThis.fetch = async (_input, init) => new Promise<Response>((_resolve, reject) => {
    init?.signal?.addEventListener("abort", () => reject(init.signal?.reason), { once: true });
  });
  const pending = browserJson("/api/auth/me", { signal: caller.signal });
  caller.abort();
  await assert.rejects(pending, (error: unknown) => error instanceof ApiError && error.kind === "aborted");
});

test("server transport accepts the Go URL and its five-second deadline", async (t) => {
  const timeout = new AbortController();
  t.mock.method(AbortSignal, "timeout", (milliseconds: number) => {
    assert.equal(milliseconds, 5000);
    return timeout.signal;
  });
  globalThis.fetch = async (input) => {
    assert.equal(String(input), "http://127.0.0.1:8080/api/v1/projects");
    return Response.json({ projects: [] });
  };
  assert.deepEqual(await requestJson(new URL("/api/v1/projects", "http://127.0.0.1:8080"), { timeoutMs: 5000 }), { projects: [] });
});
