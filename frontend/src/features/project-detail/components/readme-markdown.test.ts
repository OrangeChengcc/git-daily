import assert from "node:assert/strict";
import { test } from "node:test";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { ReadmeMarkdown, resolveReadmeUrl } from "./readme-markdown";

const sourceUrl = "https://github.com/owner/repo/blob/0123456789abcdef0123456789abcdef01234567/docs/README.md";

test("README links resolve against the repository commit and file directory", () => {
  assert.equal(resolveReadmeUrl("./demo.gif", sourceUrl, true), "https://raw.githubusercontent.com/owner/repo/0123456789abcdef0123456789abcdef01234567/docs/demo.gif");
  assert.equal(resolveReadmeUrl("/assets/demo.png", sourceUrl, true), "https://raw.githubusercontent.com/owner/repo/0123456789abcdef0123456789abcdef01234567/assets/demo.png");
  assert.equal(resolveReadmeUrl("../LICENSE", sourceUrl, false), "https://github.com/owner/repo/blob/0123456789abcdef0123456789abcdef01234567/LICENSE");
  assert.equal(resolveReadmeUrl("//cdn.example.com/demo.gif", sourceUrl, true), "https://cdn.example.com/demo.gif");
  for (const bad of ["javascript:alert(1)", "data:image/svg+xml,x", "file:///etc/passwd", "http://example.com/a.png"]) {
    assert.equal(resolveReadmeUrl(bad, sourceUrl, true), "");
  }
});

test("Markdown supports GFM and safe README HTML with direct media", () => {
  const content = '# Quick start\n\n[Start](#quick-start)\n\n| Name | Value |\n| --- | --- |\n| A | B |\n\n<picture><source srcset="javascript:alert(1)"><img src="/demo.gif" alt="Demo" onerror="alert(1)"></picture>\n\n<script>alert(1)</script><iframe src="https://evil.test"></iframe><svg onload="alert(1)"></svg>\n\n[bad](javascript:alert(1))';
  const html = renderToStaticMarkup(createElement(ReadmeMarkdown, { content, sourceUrl }));
  assert.match(html, /<table>/);
  assert.match(html, /id="user-content-quick-start"/);
  assert.match(html, /href="#user-content-quick-start"/);
  assert.match(html, /src="https:\/\/raw.githubusercontent.com\/owner\/repo\/0123456789abcdef0123456789abcdef01234567\/demo.gif"/);
  assert.match(html, /loading="lazy"/);
  assert.match(html, /referrerPolicy="no-referrer"/i);
  assert.doesNotMatch(html, /<script|<iframe|<svg|onerror|onload|javascript:|srcSet=|srcset=/i);
});
