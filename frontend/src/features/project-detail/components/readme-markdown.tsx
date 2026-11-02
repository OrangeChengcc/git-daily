import React from "react";
import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";
import rehypeRaw from "rehype-raw";
import rehypeSlug from "rehype-slug";
import rehypeSanitize, { defaultSchema } from "rehype-sanitize";

// Keep common README HTML, while removing scripts, event handlers, styles,
// frames, embedded SVG and unvalidated srcset values.
const schema = {
  ...defaultSchema,
  tagNames: [...(defaultSchema.tagNames || []), "picture", "video", "source"],
  attributes: {
    ...defaultSchema.attributes,
    img: ["src", "alt", "title", "width", "height"],
    video: ["src", "poster", "title"],
    source: ["src", "type"],
  },
};

export function resolveReadmeUrl(value: string, sourceUrl: string, media: boolean): string {
  const raw = value.trim();
  if (!raw) return "";
  if (raw.startsWith("#")) return media ? "" : `#user-content-${raw.slice(1).replace(/^user-content-/, "")}`;
  let source: URL;
  try { source = new URL(sourceUrl); } catch { return ""; }
  const match = source.pathname.match(/^\/([^/]+\/[^/]+)\/blob\/([^/]+)\/(.+)$/);
  if (source.hostname !== "github.com" || !match) return "";
  const [, repository, ref, file] = match;
  const root = media
    ? `https://raw.githubusercontent.com/${repository}/${ref}/`
    : `https://github.com/${repository}/blob/${ref}/`;
  try {
    const base = new URL(file, root);
    const url = new URL(raw.startsWith("/") && !raw.startsWith("//") ? root + raw.slice(1) : raw, base);
    if (url.username || url.password) return "";
    if (media ? url.protocol !== "https:" : !["https:", "http:", "mailto:"].includes(url.protocol)) return "";
    return url.href;
  } catch { return ""; }
}

export function ReadmeMarkdown({ content, sourceUrl }: { content: string; sourceUrl: string }) {
  return <Markdown remarkPlugins={[remarkGfm]} rehypePlugins={[rehypeRaw, rehypeSlug, [rehypeSanitize, schema]]}
    urlTransform={(url, key, node) => resolveReadmeUrl(url, sourceUrl, key === "src" || key === "poster" || node.tagName === "source")}
    components={{
      a: ({ node: _node, href, children, ...props }) => <a {...props} href={href} target={href?.startsWith("#") ? undefined : "_blank"} rel="noopener noreferrer">{children}</a>,
      // Plain img keeps the request in the user's browser, with no server proxy.
      // eslint-disable-next-line @next/next/no-img-element
      img: ({ node: _node, src, alt, ...props }) => src ? <img {...props} src={src} alt={alt || ""} loading="lazy" decoding="async" referrerPolicy="no-referrer" /> : null,
      video: ({ node: _node, children, ...props }) => <video {...props} controls preload="none">{children}</video>,
    }}
  >{content}</Markdown>;
}
