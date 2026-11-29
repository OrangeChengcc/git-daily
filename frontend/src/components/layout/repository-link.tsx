"use client";

import { Icon } from "@/components/ui/icon";

const REPOSITORY_URL = "https://github.com/OrangeChengcc/git-daily";

export function RepositoryLink() {
  return <a className="repository-link" href={REPOSITORY_URL} target="_blank" rel="noopener noreferrer"
    aria-label="在 GitHub 打开 GitDaily 仓库（新标签页）">
    <Icon name="github" />
  </a>;
}
