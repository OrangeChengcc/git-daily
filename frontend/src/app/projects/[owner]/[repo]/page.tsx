import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { ProjectDetail } from "@/features/project-detail/components/project-detail";
import { getProjectDetail } from "@/features/project-detail/api";
import { projectReturnPath } from "@/features/projects/links";

type PageProps = { params: Promise<{ owner: string; repo: string }>; searchParams: Promise<{ return_to?: string | string[] }> };
export const dynamic = "force-dynamic";

export async function generateMetadata({ params }: PageProps): Promise<Metadata> {
  const { owner, repo } = await params;
  const project = await getProjectDetail(owner, repo);
  return project
    ? { title: `${project.displayName} · GitDaily`, description: project.description }
    : { title: "项目未找到 · GitDaily" };
}

export default async function ProjectDetailPage({ params, searchParams }: PageProps) {
  const { owner, repo } = await params;
  const project = await getProjectDetail(owner, repo);
  if (!project) notFound();
  const returnTo = projectReturnPath((await searchParams).return_to);
  return <ProjectDetail key={project.id} project={project} returnTo={returnTo} />;
}
