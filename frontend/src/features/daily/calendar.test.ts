import assert from "node:assert/strict";
import test from "node:test";
import { calendarDays, dailyDate, dailyHref, parseDailyDate, shiftCalendarMonth } from "./calendar";

test("daily date changes at Shanghai midnight independently of host timezone", () => {
  assert.equal(dailyDate(new Date("2026-11-06T15:59:59Z")), "2026-11-06");
  assert.equal(dailyDate(new Date("2026-11-06T16:00:00Z")), "2026-11-07");
});

test("date selection rejects impossible, future and ambiguous query values", () => {
  const today = "2026-11-02";
  for (const invalid of [undefined, "", "2026-2-1", "2026-02-30", "2025-02-29", "2026-13-01", "2026-11-03", "0000-01-01", ["2026-11-01", today]]) {
    assert.equal(parseDailyDate(invalid, today), today);
  }
  assert.equal(parseDailyDate("2024-02-29", today), "2024-02-29");
  assert.equal(parseDailyDate("2026-11-01", today), "2026-11-01");
});

test("calendar uses complete Monday-first weeks across month and year boundaries", () => {
  const november = calendarDays("2026-11");
  assert.equal(november.length, 42);
  assert.deepEqual(november[0], { date: "2026-10-26", day: 26, inMonth: false });
  assert.deepEqual(november[6], { date: "2026-11-01", day: 1, inMonth: true });
  assert.equal(november.filter(day => day.inMonth).length, 30);
  assert.equal(calendarDays("2024-02").filter(day => day.inMonth).length, 29);
  assert.equal(calendarDays("2026-06")[0].date, "2026-06-01");
  assert.equal(calendarDays("2027-01")[0].date, "2026-12-28");
});

test("month navigation crosses year boundaries and today has a canonical link", () => {
  assert.equal(shiftCalendarMonth("2026-01", -1), "2025-12");
  assert.equal(shiftCalendarMonth("2026-12", 1), "2027-01");
  assert.equal(dailyHref("2026-11-02", "2026-11-02"), "/daily");
  assert.equal(dailyHref("2026-11-01", "2026-11-02"), "/daily?date=2026-11-01");
});
