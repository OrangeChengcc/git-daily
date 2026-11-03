import { Suspense } from "react";
import Link from "next/link";
import { BrandMark } from "@/components/ui/brand-mark";
import { HeaderUtilities } from "@/components/ui/header-utilities";
import { Login } from "@/features/auth/components/login";
import { SiteFooter } from "@/components/ui/site-footer";

export default function LoginPage() {
  return <>
    <header className="header-wrap"><div className="header shell login-header">
      <Link className="brand" href="/daily"><BrandMark /></Link><HeaderUtilities />
    </div></header>
    <Suspense fallback={<main className="login-page shell"><p role="status">正在加载…</p></main>}><Login /></Suspense>
    <SiteFooter />
  </>;
}
