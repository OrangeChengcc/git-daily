"use client";

import { ThemeToggle } from "@/components/ui/theme-toggle";
import { useRepository } from "@/features/site-repository/repository-provider";
import { RepositoryStar } from "@/features/site-repository/repository-star";

export function HeaderUtilities({ starCount }: { starCount?: number | null }) {
  const repository = useRepository();
  const count = starCount !== undefined ? starCount : repository.stars;
  const validCount = count !== null && Number.isSafeInteger(count) && count >= 0 ? count : null;
  const label = validCount === null ? "Star 数待更新" : `${validCount.toLocaleString("en-US")} Stars`;

  return <div className="header-utilities">
    <ThemeToggle />
    <RepositoryStar count={validCount} label={label} />
  </div>;
}
