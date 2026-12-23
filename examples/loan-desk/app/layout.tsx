import "./fonts.css";
import "@lowcode/core/page.css";
import "@lowcode/forms/style.css";
import "@lowcode/dashboards/style.css";
import "@lowcode/tables/style.css";
import "@lowcode/flow/style.css";
import "@lowcode/look/style.css";
import "./desk.css";

export const metadata = { title: "ระบบยืมครุภัณฑ์" };
export default function Layout({ children }: { children: React.ReactNode }) {
  return <html lang="th" suppressHydrationWarning><body>{children}</body></html>;
}
