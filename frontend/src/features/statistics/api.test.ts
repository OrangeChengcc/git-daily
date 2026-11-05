import assert from "node:assert/strict";
import { afterEach, test } from "node:test";
import { ApiError } from "@/lib/api/request";
import { recordVisit } from "./api";

const originalFetch = globalThis.fetch;
afterEach(() => { globalThis.fetch = originalFetch; });

test("visit retries send the caller's unchanged ID and preserve real zero counts", async () => {
  const visitId = "196d7e07-f17c-4e6e-ae35-7c34b55c51f3";
  const bodies: unknown[] = [];
  globalThis.fetch = async (input, init) => {
    assert.equal(input, "/api/stats/visits");
    assert.equal(init?.method, "POST");
    bodies.push(JSON.parse(String(init?.body)));
    return Response.json({ totalVisits: 0, totalRegisteredUsers: 0 });
  };
  assert.deepEqual(await recordVisit(visitId), { totalVisits: 0, totalRegisteredUsers: 0 });
  await recordVisit(visitId);
  assert.deepEqual(bodies, [{ visitId }, { visitId }]);
});

test("missing, negative, fractional, and unsafe statistics cannot reach the footer", async () => {
  for (const payload of [null, {}, { totalVisits: -1, totalRegisteredUsers: 0 },
    { totalVisits: 1, totalRegisteredUsers: 0.5 }, { totalVisits: Number.MAX_SAFE_INTEGER + 1, totalRegisteredUsers: 0 }]) {
    globalThis.fetch = async () => Response.json(payload);
    await assert.rejects(recordVisit("visit"), (error: unknown) => error instanceof ApiError && error.kind === "invalid_response");
  }
});
