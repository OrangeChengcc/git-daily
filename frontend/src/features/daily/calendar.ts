export function dailyDate(now: Date): string {
  return new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Shanghai", year: "numeric", month: "2-digit", day: "2-digit" }).format(now);
}

export function parseDailyDate(value: string | string[] | undefined, today: string): string {
  if (typeof value !== "string" || !/^\d{4}-\d{2}-\d{2}$/.test(value) || value < "0001-01-01" || value > today) return today;
  const parsed = new Date(`${value}T12:00:00Z`);
  return Number.isFinite(parsed.getTime()) && parsed.toISOString().slice(0, 10) === value ? value : today;
}

export function shiftCalendarMonth(month: string, offset: number): string {
  const date = new Date(`${month}-01T12:00:00Z`);
  date.setUTCMonth(date.getUTCMonth() + offset);
  return date.toISOString().slice(0, 7);
}

export function calendarDays(month: string): { date: string; day: number; inMonth: boolean }[] {
  const first = new Date(`${month}-01T12:00:00Z`);
  const mondayOffset = (first.getUTCDay() + 6) % 7;
  return Array.from({ length: 42 }, (_, index) => {
    const date = new Date(first);
    date.setUTCDate(1 - mondayOffset + index);
    const value = date.toISOString().slice(0, 10);
    return { date: value, day: date.getUTCDate(), inMonth: value.startsWith(month) };
  });
}

export function dailyHref(date: string, today: string): string {
  return date === today ? "/daily" : `/daily?date=${date}`;
}
