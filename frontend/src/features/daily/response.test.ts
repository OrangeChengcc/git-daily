import assert from "node:assert/strict";
import test from "node:test";
import { parseDailyResponse } from "./response";

function response(count = 10) {
  return {
    date: "2026-11-06", today: "2026-11-07", startDate: "2026-11-06", unavailable: false,
    projects: Array.from({ length: count }, (_, i) => ({
      id: `stable/repo${count - i}`, description: "简介", language: "Go", stars: count - i,
      dataAvailable: true, archived: false, disabled: false, topics: [],
    })),
  };
}

test("daily response preserves published order, larger counts and now unavailable historical members", () => {
  const data = response(20);
  data.projects[0].archived = true;
  data.projects[1].disabled = true;
  data.projects[2].dataAvailable = false;
  const parsed = parseDailyResponse(data);
  assert.equal(parsed.projects.length, 20);
  assert.deepEqual(parsed.projects.map(project => project.id), data.projects.map(project => project.id));
  assert.equal(parsed.projects[0].displayName, "repo20");
  assert.equal(parsed.backendUnavailable, false);
});

test("daily response accepts a genuinely empty publication and rejects corrupt dates or duplicate entries", () => {
  assert.equal(parseDailyResponse(response(0)).projects.length, 0);
  for (const invalid of [null, { ...response(), projects: null }, { ...response(), date: "2026-02-30" },
    { ...response(), date: "2026-11-05" }, { ...response(), date: "2026-11-08" },
    { ...response(), projects: [response().projects[0], response().projects[0]] },
    { ...response(), projects: [{ ...response().projects[0], stars: -1 }] }]) {
    assert.throws(() => parseDailyResponse(invalid));
  }
});
