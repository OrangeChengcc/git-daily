"use client";

import { useStatistics } from "@/features/statistics/statistics-provider";

export function SiteFooter({ note = "数据来源：GitHub" }: { note?: string }) {
  const { totals, error, retry } = useStatistics();
  return <footer className="footer-wrap">
    <div className="footer shell">
      <div className="footer-legal">
        <a href="https://www.orangecc.space" target="_blank" rel="noopener noreferrer">© 2026 Chenglintao</a>
        <span>皖ICP备2026039866号</span>
      </div>
      <div className="site-statistics" aria-label="网站累计统计">
        {error ? <span>统计暂时不可用 <button type="button" onClick={() => void retry()}>重试</button></span> : <>
          <span>累计访问 <strong>{totals ? totals.totalVisits.toLocaleString("zh-CN") : "—"}</strong> 次</span>
          <span aria-hidden="true">·</span>
          <span>注册用户 <strong>{totals ? totals.totalRegisteredUsers.toLocaleString("zh-CN") : "—"}</strong> 位</span>
        </>}
      </div>
      <span className="footer-note">{note}</span>
    </div>
  </footer>;
}
