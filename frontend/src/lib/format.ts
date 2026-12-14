// Money is integer satang end to end; formatting is presentation only (AGENTS.md money rule).
const thb = new Intl.NumberFormat("th-TH", {
  style: "currency",
  currency: "THB",
  maximumFractionDigits: 0,
});

export function formatSatang(satang: number): string {
  return thb.format(satang / 100);
}

// Gregorian calendar on purpose: Buddhist Era display is an open decision (DR-48).
const TZ = "Asia/Bangkok";
const weekday = new Intl.DateTimeFormat("th-TH-u-ca-gregory", { weekday: "short", timeZone: TZ });
const weekdayLong = new Intl.DateTimeFormat("th-TH-u-ca-gregory", { weekday: "long", timeZone: TZ });
const dayMonth = new Intl.DateTimeFormat("th-TH-u-ca-gregory", { day: "numeric", month: "short", timeZone: TZ });
const isoDay = new Intl.DateTimeFormat("en-CA", { timeZone: TZ });

export interface DayOption {
  iso: string;
  weekday: string;
  weekdayLong: string;
  dayMonth: string;
}

export function nextDays(count: number, from = new Date()): DayOption[] {
  return Array.from({ length: count }, (_, i) => {
    const d = new Date(from.getTime() + i * 86_400_000);
    return {
      iso: isoDay.format(d),
      weekday: weekday.format(d),
      weekdayLong: weekdayLong.format(d),
      dayMonth: dayMonth.format(d),
    };
  });
}

const pad = (n: number) => String(n).padStart(2, "0");
export function hourRange(hour: number): string {
  return `${pad(hour)}:00–${pad(hour + 1)}:00`;
}
