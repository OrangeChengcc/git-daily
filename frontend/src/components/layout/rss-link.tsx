"use client";

import { Icon } from "@/components/ui/icon";

export const TRENDING_WEEKLY_FEED_PATH = "/api/v1/trending/weekly/feed.xml";

export function RssLink() {
  return <a className="rss-link" href={TRENDING_WEEKLY_FEED_PATH} type="application/rss+xml" target="_blank" rel="noopener noreferrer"
    aria-label="订阅 GitDaily 本周趋势榜 RSS（新标签页）" title="本周趋势榜 RSS">
    <Icon name="rss" />
  </a>;
}
