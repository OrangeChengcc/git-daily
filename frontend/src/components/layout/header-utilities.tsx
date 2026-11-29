"use client";

import { ThemeToggle } from "@/components/ui/theme-toggle";
import { RepositoryLink } from "@/components/layout/repository-link";

export function HeaderUtilities() {
  return <div className="header-utilities">
    <ThemeToggle />
    <RepositoryLink />
  </div>;
}
