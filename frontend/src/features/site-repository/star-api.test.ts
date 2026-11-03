import assert from "node:assert/strict";
import { afterEach, test } from "node:test";
import { getRepositoryStar, RepositoryStarError, starRepository } from "./star-api";

const originalFetch = globalThis.fetch;
afterEach(() => { globalThis.fetch = originalFetch; });

test("Star status preserves false and rejects malformed upstream success", async () => {
  globalThis.fetch = async (input, init) => {
    assert.equal(input, "/api/v1/site/repository/star");
    assert.equal(init?.cache, "no-store");
    return Response.json({ starred: false });
  };
  assert.equal(await getRepositoryStar(), false);
  globalThis.fetch = async () => Response.json({});
  await assert.rejects(getRepositoryStar(), /Invalid/);
});

test("Star write needs confirmation and sends an idempotent PUT", async () => {
  globalThis.fetch = async (_input, init) => {
    assert.equal(init?.method, "PUT");
    assert.equal(init?.body, undefined);
    return new Response(null, { status: 204 });
  };
  await starRepository();
  globalThis.fetch = async () => Response.json({ starred: false });
  await assert.rejects(starRepository(), /not confirmed/);
});

test("Origin rejection remains distinct from GitHub reauthorization", async () => {
  for (const [status, code] of [[403, "origin_rejected"], [409, "github_reauthorization_required"], [401, "login_required"]] as const) {
    globalThis.fetch = async () => Response.json({ code, error: "untrusted upstream text" }, { status });
    await assert.rejects(starRepository(), (error: unknown) => {
      assert.ok(error instanceof RepositoryStarError);
      assert.equal(error.code, code);
      assert.equal(error.status, status);
      assert.ok(!error.message.includes("untrusted"));
      return true;
    });
  }
});

test("Rate-limit errors preserve Retry-After even without a JSON body", async () => {
  globalThis.fetch = async () => new Response("not JSON", { status: 429, headers: { "Retry-After": "120" } });
  await assert.rejects(getRepositoryStar(), (error: unknown) => {
    assert.ok(error instanceof RepositoryStarError);
    assert.equal(error.status, 429);
    assert.equal(error.retryAfter, 120);
    return true;
  });
});
