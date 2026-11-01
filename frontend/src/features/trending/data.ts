export const periods = [
  { value: "daily", label: "今日", growth: "今日新增" },
  { value: "weekly", label: "本周", growth: "本周新增" },
  { value: "monthly", label: "本月", growth: "本月新增" },
] as const;

export type Period = typeof periods[number]["value"];
export function parsePeriod(value: string | null): Period {
  return periods.find((period) => period.value === value)?.value ?? "daily";
}
