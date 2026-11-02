"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Icon } from "@/components/ui/icon";
import { useAuth } from "../auth-provider";

const messages: Record<string, string> = {
  unavailable: "登录服务暂时不可用，请稍后重试。",
  expired: "本次登录已失效，请重新发起登录。",
  denied: "你已取消 GitHub 授权，可以随时重新登录。",
  github: "暂时无法完成 GitHub 授权，请重试。",
  github_network: "登录服务暂时无法连接 GitHub，请稍后重新发起登录。",
};

export function Login() {
  const { user, loginEnabled, loading, error, refresh } = useAuth();
  const params = useSearchParams();
  const returnTo = params.get("return_to") || "/daily";
  const message = messages[params.get("error") || ""];

  return <main className="login-page shell">
    <section className="login-card" aria-labelledby="login-title">
      <span className="login-mark"><Icon name="github" /></span>
      <h1 id="login-title">{user ? "你已登录 GitDaily" : "登录 GitDaily"}</h1>
      <p className="login-description">{user ? `欢迎回来，${user.displayName || user.githubLogin}。` : "使用 GitHub 账号，开启你的开源探索。"}</p>
      {message && !user && <p className="login-notice" role="status">{message}</p>}
      {error && <p className="login-notice" role="alert">{error}</p>}
      {loading ? <p className="login-hint" role="status">正在获取登录状态…</p> : user ?
        <Link className="login-primary" href="/daily">返回首页</Link> : error ?
        <button className="login-primary" type="button" onClick={() => void refresh()}>重试</button> : loginEnabled ?
        <a className="login-primary" href={`/api/auth/github?return_to=${encodeURIComponent(returnTo)}`}><Icon name="github" />使用 GitHub 登录</a> :
        <p className="login-hint" role="status">登录暂未开放，请稍后再来。</p>}
      {!user && <p className="login-hint">仅请求公开账号资料，无需提供密码或授予仓库权限。</p>}
      <Link className="login-back" href="/daily">{user ? "查看每日推荐" : "先逛逛，返回首页"}</Link>
    </section>
  </main>;
}
