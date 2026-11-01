"use client";

import Link from "next/link";
import { Suspense, useEffect, useRef } from "react";
import { usePathname, useSearchParams } from "next/navigation";
import { Icon } from "@/components/ui/icon";
import { useAuth } from "../auth-provider";

export function AuthMenu() {
  return <Suspense fallback={<span className="auth-menu auth-loading" />}><AuthMenuContent /></Suspense>;
}

function AuthMenuContent() {
  const { user, loading, busy, error, refresh, logout } = useAuth();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const returnTo = pathname + (searchParams.size ? `?${searchParams.toString()}` : "");
  const menu = useRef<HTMLDetailsElement>(null);

  useEffect(() => {
    if (!user) return;
    const onPointerDown = (event: PointerEvent) => {
      if (menu.current && event.target instanceof Node && !menu.current.contains(event.target)) menu.current.open = false;
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape" && menu.current?.open) {
        menu.current.open = false;
        menu.current.querySelector("summary")?.focus();
      }
    };
    document.addEventListener("pointerdown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("pointerdown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [user]);

  if (loading) return <span className="auth-menu auth-loading" aria-label="正在获取登录状态" />;
  if (!user && error) return <button className="auth-menu auth-login" type="button" onClick={() => void refresh()}>重试登录状态</button>;
  if (!user) return <Link className="auth-menu auth-login" href={`/login?return_to=${encodeURIComponent(returnTo)}`}>
    <Icon name="github" /><span>登录</span>
  </Link>;

  return <details ref={menu} className="auth-menu auth-account">
    <summary aria-label={`${user.githubLogin}，账号菜单`}>
      <span className="auth-avatar">
        {user.githubLogin.slice(0, 1).toUpperCase()}
        {user.avatarUrl && <img src={user.avatarUrl} alt="" width={28} height={28} referrerPolicy="no-referrer" onError={(event) => { event.currentTarget.hidden = true; }} />}
      </span>
      <span className="auth-account-name">{user.githubLogin}</span><Icon name="chevron" />
    </summary>
    <div className="auth-dropdown">
      <p>{user.displayName || user.githubLogin}<span>@{user.githubLogin}</span></p>
      <p className="auth-registration">第 {user.registrationNumber.toLocaleString("zh-CN")} 位注册用户</p>
      <button type="button" disabled={busy} onClick={() => void logout()}>{busy ? "正在退出…" : "退出登录"}</button>
      {error && <span className="auth-error" role="alert">{error}</span>}
    </div>
  </details>;
}
