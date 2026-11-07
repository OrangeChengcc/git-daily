import assert from "node:assert/strict";
import { test } from "node:test";
import { projectDetailHref, projectReturnPath } from "./links";

test("project detail links preserve the search query including reserved characters", () => {
  const source = `/search?q=${encodeURIComponent("浏览器 C++ & 自动化")}`;
  const detail = new URL(projectDetailHref("microsoft/playwright", source), "https://gitdaily.example");
  assert.equal(detail.pathname, "/projects/microsoft/playwright");
  assert.equal(projectReturnPath(detail.searchParams.get("return_to")), source);
  assert.equal(projectDetailHref("microsoft/playwright"), "/projects/microsoft/playwright");
});

test("project return links allow only local list pages and safely handle missing or repeated parameters", () => {
  for (const value of [undefined, ["/search", "/daily"], "https://outside.example/search", "//outside.example/search", "/\\outside.example/search", "/search\n", "/projects/owner/repo", "/login"]) {
    assert.equal(projectReturnPath(value), "/daily");
  }
  for (const value of ["/daily?date=2026-11-07", "/trending?period=weekly", "/saved?page=2", "/search?q=browser#results"]) {
    assert.equal(projectReturnPath(value), value);
  }
});

test("Trending, Top100 and saved detail links preserve their selected list state", () => {
  for (const source of ["/trending?period=weekly", "/trending?board=top100&page=3", "/saved?q=C%2B%2B&page=2"]) {
    const detail = new URL(projectDetailHref("owner/repo", source), "https://gitdaily.example");
    assert.equal(projectReturnPath(detail.searchParams.get("return_to")), source);
  }
});
