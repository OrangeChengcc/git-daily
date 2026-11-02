import type { Metadata } from "next";
import { SavedProjects } from "@/features/projects/components/saved-projects";
import { getProjects } from "@/features/projects/api";

export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: "收藏 · GitDaily",
  description: "查看、搜索和整理你收藏的开源项目。",
};

export default async function SavedPage() {
  const data = await getProjects();
  return <SavedProjects {...data} renderedAt={Date.now()} />;
}
