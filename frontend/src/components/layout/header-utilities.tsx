"use client";

import { ThemeToggle } from "@/components/ui/theme-toggle";
import { RepositoryLink } from "@/components/layout/repository-link";
import { RssLink } from "@/components/layout/rss-link";

export function HeaderUtilities() {
  return <div className="header-utilities">
    <ThemeToggle />
    <RssLink />
    <RepositoryLink />
  </div>;
}
