import { redirect } from "next/navigation";

export const dynamic = "force-dynamic";

export default async function Home({ searchParams }: {
  searchParams: Promise<{ view?: string | string[] }>;
}) {
  const params = await searchParams;
  redirect(params.view === "saved" ? "/saved" : "/daily");
}
