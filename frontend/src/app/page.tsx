import { GitDaily } from "@/features/projects/components/gitdaily";
import { getProjects } from "@/features/projects/api";

export const dynamic = "force-dynamic";

export default async function Home() {
  const data = await getProjects();
  return <GitDaily {...data} renderedAt={Date.now()} />;
}
