import assert from "node:assert/strict";
import test from "node:test";
import { parseTop100Response, parseTrendingResponse } from "./response";
import { TOP100_PAGE_SIZE } from "./top100-data";

function project(index = 0) {
  return { id: `owner/repo${index + 1}`, description: "简介", language: "Go", stars: 10,
    growth: 3, calculatedAt: "2026-11-29T00:00:00Z", rank: index + 1 };
}

test("trending response preserves period, empty results and presentation", () => {
  const data = { period: "daily", page: 1, pageSize: 15, total: 2, unavailable: false,
    updatedAt: "2026-11-29T00:00:00Z", projects: [project(0), project(1)] };
  const parsed = parseTrendingResponse(data, "daily");
  assert.equal(parsed.backendUnavailable, false);
  assert.equal(parsed.projects[0].displayName, "repo1");
  assert.equal(parseTrendingResponse({ ...data, total: 0, projects: [] }, "daily").total, 0);
});

test("trending response rejects contract violations", () => {
  const data = { period: "daily", page: 1, pageSize: 15, total: 1, unavailable: false,
    updatedAt: "2026-11-29T00:00:00Z", projects: [project()] };
  for (const invalid of [null, { ...data, period: "weekly" }, { ...data, page: 2 },
    { ...data, total: 2 }, { ...data, projects: [{ ...project(), growth: -1 }] },
    { ...data, projects: [{ ...project(), calculatedAt: "not-a-date" }] },
    { ...data, projects: [{ ...project(), stars: -1 }] }]) {
    assert.throws(() => parseTrendingResponse(invalid, "daily"));
  }
});

test("top100 response keeps rank continuity and empty-board semantics", () => {
  const projects = Array.from({ length: TOP100_PAGE_SIZE }, (_, index) => project(index));
  const data = { page: 1, pageSize: TOP100_PAGE_SIZE, total: TOP100_PAGE_SIZE,
    unavailable: false, updatedAt: "2026-11-29T00:00:00Z", projects };
  const parsed = parseTop100Response(data, 1);
  assert.equal(parsed.projects[TOP100_PAGE_SIZE - 1].rank, TOP100_PAGE_SIZE);
  assert.equal(parseTop100Response({ page: 1, pageSize: TOP100_PAGE_SIZE, total: 0,
    unavailable: true, updatedAt: null, projects: [] }, 1).backendUnavailable, false);
});

test("top100 response rejects broken pagination or ranks", () => {
  const projects = Array.from({ length: TOP100_PAGE_SIZE }, (_, index) => project(index));
  const data = { page: 1, pageSize: TOP100_PAGE_SIZE, total: 40,
    unavailable: false, updatedAt: "2026-11-29T00:00:00Z", projects };
  for (const invalid of [null, { ...data, page: 3 }, { ...data, total: 1000 },
    { ...data, projects: projects.slice(0, 5) },
    { ...data, projects: [{ ...projects[0], rank: 2 }] },
    { ...data, total: 0, unavailable: false },
    { ...data, updatedAt: null }]) {
    assert.throws(() => parseTop100Response(invalid, 1));
  }
});
