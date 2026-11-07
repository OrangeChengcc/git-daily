"use client";

import Link, { useLinkStatus } from "next/link";
import { useState } from "react";
import { Icon } from "@/components/ui/icon";
import { calendarDays, dailyHref, shiftCalendarMonth } from "../calendar";

const weekdays = ["一", "二", "三", "四", "五", "六", "日"];

function DayNumber({ day }: { day: number }) {
  const { pending } = useLinkStatus();
  return <span className={pending ? "daily-calendar-pending" : undefined}>{day}</span>;
}

export function DailyCalendar({ date, today, startDate }: { date: string; today: string; startDate: string }) {
  const [month, setMonth] = useState(date.slice(0, 7));
  const [expanded, setExpanded] = useState(false);
  const [year, monthNumber] = month.split("-").map(Number);
  const days = calendarDays(month);
  const canReturnToToday = month !== today.slice(0, 7) || date !== today;

  return <aside className={`daily-calendar${expanded ? " is-expanded" : ""}`} aria-label="每日推荐日历">
    <div className="daily-calendar-heading"><button type="button" className="daily-calendar-expand" aria-expanded={expanded} aria-controls="daily-calendar-content" onClick={() => setExpanded(!expanded)}>{expanded ? "收起历史推荐" : "点我展开历史推荐"}<Icon name="chevron" /></button></div>
    <div className="daily-calendar-content" id="daily-calendar-content" hidden={!expanded}>
      <div className="daily-calendar-toolbar">
        <button type="button" className="daily-month-arrow previous" aria-label="上个月" disabled={month <= startDate.slice(0, 7)} onClick={() => setMonth(shiftCalendarMonth(month, -1))}><Icon name="chevron" /></button>
        <div className={`daily-calendar-month${canReturnToToday ? " can-return" : ""}`}>
          <h3 id="daily-calendar-month" aria-live="polite">{year} 年 {monthNumber} 月</h3>
          {canReturnToToday && <Link className="daily-calendar-today" href="/daily" prefetch={false} scroll={false} onClick={() => setMonth(today.slice(0, 7))}>回到今日</Link>}
        </div>
        <button type="button" className="daily-month-arrow next" aria-label="下个月" disabled={month >= today.slice(0, 7)} onClick={() => setMonth(shiftCalendarMonth(month, 1))}><Icon name="chevron" /></button>
      </div>
      <table className="daily-calendar-grid" aria-labelledby="daily-calendar-month">
        <thead><tr>{weekdays.map(day => <th key={day} scope="col">{day}</th>)}</tr></thead>
        <tbody>{Array.from({ length: 6 }, (_, week) => <tr key={week}>{days.slice(week * 7, week * 7 + 7).map(day => {
          const future = day.date > today;
          const unavailable = future || day.date < startDate;
          const className = `daily-calendar-day${!day.inMonth ? " outside" : ""}${day.date === today ? " today" : ""}`;
          const label = `${day.date.replace("-", "年").replace("-", "月")}日${day.date === today ? "，今天" : ""}${day.date === date ? "，已选择" : ""}的每日推荐`;
          return <td key={day.date}>{unavailable
            ? <span className={`${className} future`} aria-disabled="true" title={future ? "这一天还没有到来" : "这一天尚未启用每日推荐"}>{day.day}</span>
            : <Link className={className} href={dailyHref(day.date, today)} prefetch={false} scroll={false} aria-label={label} aria-current={day.date === date ? "date" : undefined}><DayNumber day={day.day} /></Link>}</td>;
        })}</tr>)}</tbody>
      </table>
    </div>
  </aside>;
}
