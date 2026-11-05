"use client";

import { useEffect, useId, useRef, useState } from "react";
import { Icon } from "@/components/ui/icon";
import { useAuth } from "@/features/auth/auth-provider";
import { githubLoginUrl } from "@/features/auth/api";
import { useRepositoryStar } from "./star-provider";

export function RepositoryStar({ count, label }: { count: number | null; label: string }) {
  const { user, loading: authLoading, error: authError, loginEnabled, refresh } = useAuth();
  const { state, starred, retryAt, check, star: submitStar, clearExpiredLimit } = useRepositoryStar();
  const [open, setOpen] = useState(false);
  const [retrySeconds, setRetrySeconds] = useState(0);
  const root = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLAnchorElement>(null);
  const closeTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const panelId = useId();

  function show() {
    if (closeTimer.current) clearTimeout(closeTimer.current);
    setOpen(true);
  }

  useEffect(() => {
    if (!retryAt) { setRetrySeconds(0); return; }
    const update = () => {
      setRetrySeconds(Math.max(0, Math.ceil((retryAt - Date.now()) / 1000)));
      clearExpiredLimit();
    };
    update();
    const timer = setInterval(update, 1000);
    return () => clearInterval(timer);
  }, [retryAt, clearExpiredLimit]);

  useEffect(() => {
    if (open && user && !authLoading) void check().catch(() => {});
  }, [open, user?.id, authLoading, check]);

  useEffect(() => () => { if (closeTimer.current) clearTimeout(closeTimer.current); }, []);

  useEffect(() => {
    if (!open) return;
    const outside = (event: PointerEvent) => {
      if (event.target instanceof Node && !root.current?.contains(event.target)) setOpen(false);
    };
    const escape = (event: KeyboardEvent) => {
      if (event.key !== "Escape") return;
      if (root.current?.contains(document.activeElement)) trigger.current?.focus();
      setOpen(false);
    };
    document.addEventListener("pointerdown", outside);
    document.addEventListener("keydown", escape);
    return () => {
      document.removeEventListener("pointerdown", outside);
      document.removeEventListener("keydown", escape);
    };
  }, [open]);

  function login(reauthorize = false) {
    const returnTo = window.location.pathname + window.location.search;
    window.location.assign(reauthorize ? githubLoginUrl(returnTo) : `/login?return_to=${encodeURIComponent(returnTo)}`);
  }

  async function star() {
    if (authLoading || state === "checking" || state === "saving") return;
    if (authError && !user) { void refresh(); return; }
    if (!user || state === "login") { login(); return; }
    if (state === "permission") { login(true); return; }
    if (state === "origin") { window.location.reload(); return; }
    if (state === "limited" || starred) return;
    // The provider shares the pending write and publishes success/errors across pages.
    await submitStar().catch(() => {});
  }

  const busy = authLoading || state === "checking" || state === "saving";
  const disabled = busy || starred || state === "limited" || (!user && !authError && !loginEnabled);
  let title = "点个 Star 吧";
  let message = <>@OrangeChengcc <span>快乐值 +100</span></>;
  if (authLoading) { title = "稍等一下…"; message = <>正在获取登录状态</>; }
  else if (state === "checking") { title = "稍等一下…"; message = <>正在查看 Star 状态</>; }
  else if (state === "saving") { title = "正在点亮…"; message = <>快乐值充值中</>; }
  else if (starred) { title = "已 Star，感谢！"; message = <>@OrangeChengcc <span>快乐值已 +100</span></>; }
  else if (state === "permission") { title = "重新连接 GitHub"; message = <>授权后再给快乐充值</>; }
  else if (state === "login") { title = "登录后 Star"; message = <>快乐值等你来加</>; }
  else if (state === "error") { title = "再试一次"; message = <>GitHub 走神了<span>点一下重试</span></>; }
  else if (state === "origin") { title = "刷新后重试"; message = <>请求来源校验失败</>; }
  else if (state === "limited") { title = "稍后再试"; message = <>GitHub 歇一会儿<span>{retrySeconds} 秒后可重试</span></>; }
  else if (authError && !user) { title = "重试登录状态"; message = <>快乐值稍后到账</>; }
  else if (!user && !loginEnabled) { title = "登录暂未开放"; message = <>先去 GitHub 逛逛</>; }

  return <div className="repository-star-control" ref={root}
    onPointerEnter={(event) => { if (event.pointerType === "mouse") show(); }}
    onPointerLeave={(event) => {
      if (event.pointerType === "mouse") closeTimer.current = setTimeout(() => {
        if (!root.current?.contains(document.activeElement)) setOpen(false);
      }, 140);
    }}
    onFocus={show}
    onBlur={(event) => { if (!event.currentTarget.contains(event.relatedTarget)) setOpen(false); }}>
    <a ref={trigger} className="repository-stars" href="https://github.com/OrangeChengcc/git-daily"
      target="_blank" rel="noopener noreferrer" aria-label={`在 GitHub 打开 GitDaily，${label}（新标签页）`}
      aria-expanded={open} aria-controls={panelId}
      onClick={(event) => {
        if (window.matchMedia("(hover: none)").matches) { event.preventDefault(); show(); }
      }}>
      <svg className="repository-stars-mark" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 .75a11.25 11.25 0 0 0-3.56 21.92c.56.1.77-.24.77-.54v-2.1c-3.13.68-3.79-1.33-3.79-1.33-.51-1.3-1.25-1.65-1.25-1.65-1.02-.7.08-.68.08-.68 1.13.08 1.72 1.16 1.72 1.16 1 1.72 2.64 1.22 3.28.93.1-.73.4-1.22.72-1.5-2.5-.29-5.13-1.25-5.13-5.56 0-1.23.44-2.23 1.16-3.02-.12-.29-.5-1.43.11-2.98 0 0 .95-.3 3.1 1.15a10.8 10.8 0 0 1 5.64 0c2.15-1.46 3.1-1.15 3.1-1.15.61 1.55.23 2.7.11 2.98.72.79 1.16 1.8 1.16 3.02 0 4.32-2.64 5.27-5.15 5.55.4.35.76 1.03.76 2.08v3.1c0 .3.2.65.77.54A11.25 11.25 0 0 0 12 .75Z" /></svg>
      <span className="repository-stars-total"><Icon name="star" /><span>{count === null ? "—" : new Intl.NumberFormat("en-US", { notation: "compact", maximumFractionDigits: 1 }).format(count)}</span></span>
    </a>
    <div id={panelId} className="repository-star-panel" hidden={!open}>
      <button className="repository-star-action" type="button" aria-disabled={disabled}
        aria-label={starred ? "已为 GitDaily 点亮 Star" : !user && !authError ? "登录 GitHub 后为 GitDaily 点亮 Star" : title}
        aria-busy={busy} data-starred={starred} onClick={() => { if (!disabled) void star(); }}>
        <span className="repository-star-title">{starred ? <Icon name="check" /> : <Icon name="star" />}{title}</span>
        <span className="repository-star-copy">{message}</span>
        {!user && loginEnabled && !authError && !authLoading && <span className="repository-star-login">登录 GitHub 后 Star <Icon name="arrow" /></span>}
      </button>
      <span className="sr-only" role="status">{state === "saving" || state === "error" || starred ? `${title}，${starred ? "快乐值已增加 100" : ""}` : ""}</span>
    </div>
  </div>;
}
