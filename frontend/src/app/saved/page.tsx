import type { Metadata } from "next";
import { SavedProjects } from "@/features/favorites/components/saved-projects";

export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: "收藏 · GitDaily",
  description: "查看、搜索和整理你收藏的开源项目。",
};

export default function SavedPage() {
  return <SavedProjects renderedAt={Date.now()} />;
}
