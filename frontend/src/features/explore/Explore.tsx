import { useMemo, useState } from "react";
import { t, type MessageKey } from "../../i18n/th";
import { formatSatang, hourRange, nextDays } from "../../lib/format";
import { sampleFreeCourts, sampleVenues, windows, type Surface, type WindowKey } from "./sampleVenues";

const surfaces: Array<Surface | "all"> = ["all", "hard", "clay", "turf"];
const windowKeys = Object.keys(windows) as WindowKey[];

interface Pick {
  venueId: string;
  dayIso: string;
  hour: number;
}

export function Explore() {
  const days = useMemo(() => nextDays(7), []);
  const [dayIso, setDayIso] = useState(days[0]!.iso);
  const [windowKey, setWindowKey] = useState<WindowKey>("evening");
  const [surface, setSurface] = useState<Surface | "all">("all");
  const [pick, setPick] = useState<Pick | null>(null);

  const venues = sampleVenues.filter((v) => surface === "all" || v.surface === surface);
  const pickedVenue = pick ? sampleVenues.find((v) => v.id === pick.venueId) : undefined;
  const pickedDay = pick ? days.find((d) => d.iso === pick.dayIso) : undefined;

  const change = <T,>(set: (v: T) => void) => (v: T) => {
    set(v);
    setPick(null);
  };

  return (
    <section id="explore" className="explore" aria-labelledby="explore-title">
      <h2 id="explore-title" className="explore__title">{t("explore.title")}</h2>

      <div className="filters">
        <div className="filter" role="group" aria-labelledby="f-day">
          <span id="f-day" className="filter__label">{t("filter.day")}</span>
          <div className="filter__options filter__options--days">
            {days.map((d) => (
              <button
                key={d.iso}
                type="button"
                className="chip chip--day"
                aria-pressed={d.iso === dayIso}
                onClick={() => change(setDayIso)(d.iso)}
              >
                <span className="chip__top">{d.weekday}</span>
                <span className="chip__main">{d.dayMonth}</span>
              </button>
            ))}
          </div>
        </div>

        <div className="filter" role="group" aria-labelledby="f-window">
          <span id="f-window" className="filter__label">{t("filter.window")}</span>
          <div className="filter__options">
            {windowKeys.map((k) => (
              <button key={k} type="button" className="chip" aria-pressed={k === windowKey} onClick={() => change(setWindowKey)(k)}>
                {t(`window.${k}` as MessageKey)}
              </button>
            ))}
          </div>
        </div>

        <div className="filter" role="group" aria-labelledby="f-surface">
          <span id="f-surface" className="filter__label">{t("filter.surface")}</span>
          <div className="filter__options">
            {surfaces.map((s) => (
              <button key={s} type="button" className="chip" aria-pressed={s === surface} onClick={() => change(setSurface)(s)}>
                {t(`surface.${s}` as MessageKey)}
              </button>
            ))}
          </div>
        </div>
      </div>

      {venues.length === 0 ? (
        <div className="empty" role="status">
          <h3>{t("empty.title")}</h3>
          <p>{t("empty.body")}</p>
          <button type="button" className="btn btn--ghost" onClick={() => change(setSurface)("all")}>{t("empty.reset")}</button>
        </div>
      ) : (
        <ul className="venues">
          {venues.map((v) => (
            <li key={v.id} className="venue">
              <div className="venue__info">
                <h3 className="venue__name">{v.name}</h3>
                <p className="venue__meta">
                  <span>{v.area}</span>
                  <span>{t(`surface.${v.surface}` as MessageKey)}</span>
                  <span>{t(v.indoor ? "venue.indoor" : "venue.outdoor")}</span>
                  <span>{t("venue.courts", { n: v.courts })}</span>
                </p>
                <p className="venue__price">{t("venue.from", { price: formatSatang(v.fromSatang) })}</p>
              </div>
              <ul className="slots" aria-label={t("slots.label", { venue: v.name })}>
                {windows[windowKey].map((hour) => {
                  const free = sampleFreeCourts(v, dayIso, hour);
                  const time = hourRange(hour);
                  const selected = pick?.venueId === v.id && pick.hour === hour && pick.dayIso === dayIso;
                  return (
                    <li key={hour}>
                      <button
                        type="button"
                        className="slot"
                        disabled={free === 0}
                        aria-pressed={selected}
                        aria-label={free === 0 ? t("slot.fullAria", { time }) : t("slot.freeAria", { time, n: free })}
                        onClick={() => setPick(selected ? null : { venueId: v.id, dayIso, hour })}
                      >
                        <span className="slot__time">{selected ? "✓ " : ""}{String(hour).padStart(2, "0")}:00</span>
                        <span className="slot__state">{free === 0 ? t("slot.full") : t("slot.free", { n: free })}</span>
                      </button>
                    </li>
                  );
                })}
              </ul>
            </li>
          ))}
        </ul>
      )}

      {pick && pickedVenue && pickedDay && (
        <div className="pickbar" role="region" aria-live="polite">
          <p className="pickbar__text">
            {t("pick.summary", { venue: pickedVenue.name, day: pickedDay.weekdayLong, time: hourRange(pick.hour) })}
          </p>
          <div className="pickbar__actions">
            <button type="button" className="btn btn--ghost" onClick={() => setPick(null)}>{t("pick.clear")}</button>
            <button type="button" className="btn btn--primary" disabled aria-describedby="pick-why">{t("pick.check")}</button>
          </div>
          <p id="pick-why" className="pickbar__why">{t("pick.disabledWhy")}</p>
        </div>
      )}
    </section>
  );
}
