import { t } from "./i18n/th";

// Skeleton only. Business authorization and pricing stay on the server; the UI never decides them.
export function App() {
  return (
    <main>
      <h1>{t("app.title")}</h1>
      <p>{t("app.status")}</p>
    </main>
  );
}
