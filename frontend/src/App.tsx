import { CourtHero } from "./components/CourtHero";
import { Explore } from "./features/explore/Explore";
import { t } from "./i18n/th";
import "./styles/tokens.css";
import "./styles/app.css";

// Presentation prototype. Business authorization, pricing and availability stay on the server; the UI never decides them.
export function App() {
  return (
    <>
      <a className="skip" href="#main">{t("app.skip")}</a>
      <p className="notice">{t("notice.sample")}</p>
      <header className="masthead">
        <span className="wordmark">{t("app.title")}</span>
      </header>
      <main id="main">
        <CourtHero />
        <Explore />
      </main>
      <footer className="footer">{t("footer.note")}</footer>
    </>
  );
}
