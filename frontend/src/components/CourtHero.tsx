import type { CSSProperties } from "react";
import { t } from "../i18n/th";

// Top-down doubles court, 78 x 36 units (ft). Lines are real court geometry.
export function CourtHero() {
  return (
    <section className="hero" aria-labelledby="hero-title">
      <div className="hero__copy">
        <h1 id="hero-title" className="hero__title">{t("hero.title")}</h1>
        <p className="hero__lead">{t("hero.lead")}</p>
        <a className="btn btn--primary" href="#explore">{t("hero.cta")}</a>
      </div>
      <figure className="hero__court">
        <svg viewBox="-8 -8 94 52" role="img" aria-label={t("hero.courtLabel")}>
          <rect className="court__surround" x="-8" y="-8" width="94" height="52" />
          <rect className="court__surface" x="0" y="0" width="78" height="36" />
          <g className="court__lines">
            <rect style={{ "--len": 228 } as CSSProperties} x="0" y="0" width="78" height="36" />
            <line style={{ "--len": 78 } as CSSProperties} x1="0" y1="4.5" x2="78" y2="4.5" />
            <line style={{ "--len": 78 } as CSSProperties} x1="0" y1="31.5" x2="78" y2="31.5" />
            <line style={{ "--len": 27 } as CSSProperties} x1="18" y1="4.5" x2="18" y2="31.5" />
            <line style={{ "--len": 27 } as CSSProperties} x1="60" y1="4.5" x2="60" y2="31.5" />
            <line style={{ "--len": 42 } as CSSProperties} x1="18" y1="18" x2="60" y2="18" />
            <line style={{ "--len": 1.5 } as CSSProperties} x1="0" y1="18" x2="1.5" y2="18" />
            <line style={{ "--len": 1.5 } as CSSProperties} x1="76.5" y1="18" x2="78" y2="18" />
          </g>
          <line className="court__net" x1="39" y1="-2" x2="39" y2="38" />
        </svg>
      </figure>
    </section>
  );
}
