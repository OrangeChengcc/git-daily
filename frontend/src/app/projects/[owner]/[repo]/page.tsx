import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { ProjectDetail } from "@/features/project-detail/components/project-detail";
import { detailExamples, getProjectDetail, isRepositoryPath } from "@/features/project-detail/data";

type PageProps = { params: Promise<{ owner: string; repo: string }> };

export function generateStaticParams() {
  return detailExamples.map(id => { const [owner, repo] = id.split("/"); return { owner, repo }; });
}

export async function generateMetadata({ params }: PageProps): Promise<Metadata> {
  const { owner, repo } = await params;
  if (!isRepositoryPath(owner, repo)) return { title: "项目未找到 · GitDaily" };
  const project = getProjectDetail(owner, repo);
  return { title: `${project.displayName} · GitDaily`, description: project.description };
}

export default async function ProjectDetailPage({ params }: PageProps) {
  const { owner, repo } = await params;
  if (!isRepositoryPath(owner, repo)) notFound();
  const project = getProjectDetail(owner, repo);
  return <ProjectDetail key={project.id} project={project} />;
}
