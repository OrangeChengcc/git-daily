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
    if (String(input).startsWith("/api/stats/visit-token?")) return Response.json({ visitToken: "signed-proof" });
    assert.equal(input, "/api/stats/visits");
    assert.equal(init?.method, "POST");
    bodies.push(JSON.parse(String(init?.body)));
    return Response.json({ totalVisits: 0, totalRegisteredUsers: 0 });
  };
  assert.deepEqual(await recordVisit(visitId), { totalVisits: 0, totalRegisteredUsers: 0 });
  await recordVisit(visitId);
  assert.deepEqual(bodies, [{ visitId, visitToken: "signed-proof" }, { visitId, visitToken: "signed-proof" }]);
});

test("missing, negative, fractional, and unsafe statistics cannot reach the footer", async () => {
  for (const payload of [null, {}, { totalVisits: -1, totalRegisteredUsers: 0 },
    { totalVisits: 1, totalRegisteredUsers: 0.5 }, { totalVisits: Number.MAX_SAFE_INTEGER + 1, totalRegisteredUsers: 0 }]) {
    globalThis.fetch = async (input) => String(input).startsWith("/api/stats/visit-token?") ? Response.json({ visitToken: "signed-proof" }) : Response.json(payload);
    await assert.rejects(recordVisit("visit"), (error: unknown) => error instanceof ApiError && error.kind === "invalid_response");
  }
});

test("expired or rotated visitor cookies refresh the proof while preserving the visit ID", async () => {
  const visitId = "2680be21-13cb-413a-a2e4-4d0c92c589d3";
  let issued = 0;
  const bodies: { visitId: string; visitToken: string }[] = [];
  globalThis.fetch = async (input, init) => {
    if (String(input).startsWith("/api/stats/visit-token?")) {
      issued++;
      return Response.json({ visitToken: `proof-${issued}` });
    }
    bodies.push(JSON.parse(String(init?.body)));
    if (bodies.length === 1) return Response.json({ error: "invalid proof" }, { status: 403 });
    return Response.json({ totalVisits: 1, totalRegisteredUsers: 0 });
  };
  await assert.rejects(recordVisit(visitId), (error: unknown) => error instanceof ApiError && error.status === 403);
  await recordVisit(visitId);
  assert.deepEqual(bodies, [{ visitId, visitToken: "proof-1" }, { visitId, visitToken: "proof-2" }]);
});
