"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { BrandMark } from "@/components/ui/brand-mark";
import { HeaderUtilities } from "@/components/ui/header-utilities";
import { AuthMenu } from "@/features/auth/components/auth-menu";
import { useFavorites } from "@/features/favorites/favorites-provider";

const navigation = [
  { id: "daily", href: "/daily", label: "每日推荐" },
  { id: "search", href: "/search", label: "搜索" },
  { id: "trending", href: "/trending", label: "Trending" },
  { id: "saved", href: "/saved", label: "收藏" },
] as const;

export function SiteHeader() {
  const pathname = usePathname();
  const active = navigation.find((item) => item.href === pathname)?.id;
  const login = pathname === "/login";
  const prefetch = pathname === "/search" || pathname.startsWith("/projects/") ? false : undefined;
  const { saved } = useFavorites();

  function resetSavedFilters() {
    const url = new URL(window.location.href);
    url.searchParams.delete("q");
    url.searchParams.delete("page");
    window.history.replaceState(null, "", url.href);
  }

  return <header className="header-wrap"><div className={`header shell${login ? " login-header" : ""}`}>
    <Link className="brand" id={active === "saved" ? "home-link" : undefined} href="/daily" prefetch={false} aria-label="GitDaily 首页"><BrandMark /></Link>
    <div className="header-right">{!login && <nav className="nav" aria-label="主导航">
      {navigation.map((item) => {
        const current = item.id === active;
        const label = <>{item.label}{item.id === "saved" && <> <span className="saved-count" id={active === "saved" ? "saved-count" : undefined} hidden={!saved.size}>{saved.size}</span></>}</>;
        return current && item.id === "saved"
          ? <button key={item.id} type="button" className="nav-button active" aria-current="page" onClick={resetSavedFilters}>{label}</button>
          : <Link key={item.id} className={`nav-button${current ? " active" : ""}`} href={item.href}
            prefetch={item.id === "saved" ? false : prefetch} aria-current={current ? "page" : undefined}>{label}</Link>;
      })}
    </nav>}{!login && <AuthMenu />}<HeaderUtilities /></div>
  </div></header>;
}
