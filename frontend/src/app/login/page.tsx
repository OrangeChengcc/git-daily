import { Suspense } from "react";
import { Login } from "@/features/auth/components/login";
import { SiteFooter } from "@/components/layout/site-footer";

export default function LoginPage() {
  return <>
    <Suspense fallback={<main className="login-page shell"><p role="status">正在加载…</p></main>}><Login /></Suspense>
    <SiteFooter />
  </>;
}
