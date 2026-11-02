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
  scope: "GitHub 授权未包含 public_repo，无法在站内修改公开仓库 Star。请重新授权并接受该权限。",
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
      {!user && <div className="login-consent" role="note">
        <strong>GitHub 授权说明</strong>
        <p>为实现站内直接添加和取消公开仓库 Star，需要授权 <code>public_repo</code>。</p>
        <p>该权限也包含公开仓库代码及其他公开仓库操作权限。令牌只保存在后端并加密，访问令牌 8 小时后过期。</p>
      </div>}
      <Link className="login-back" href="/daily">{user ? "查看每日推荐" : "先逛逛，返回首页"}</Link>
    </section>
  </main>;
}
