import { useEffect, useState } from "react";
import { Link, Outlet } from "react-router";
import { getStatus } from "@/api/client";
import { BRAND_NAME, logo } from "@/brand/assets";
import { apiStatusLabel, consultation, nav } from "@/content/site";
import { usePageHead } from "@/hooks/usePageHead";

type ApiState = "checking" | "online" | "offline";

export function Layout() {
  const [api, setApi] = useState<ApiState>("checking");

  usePageHead();

  useEffect(() => {
    getStatus()
      .then(() => setApi("online"))
      .catch(() => setApi("offline"));
  }, []);

  return (
    <div className="layout">
      <a className="skip-link" href="#main">
        Skip to content
      </a>
      <header className="header">
        <Link to="/" className="brand">
          <img src={logo.horizontalNavy} alt={BRAND_NAME} width="216" height="37" />
        </Link>
        <nav className="nav" aria-label="Main">
          <ul className="nav-links">
            {nav.map((item) => (
              <li key={item.href}>
                <a href={item.href}>{item.label}</a>
              </li>
            ))}
          </ul>
          <a className="button-primary button-small" href={consultation.href}>
            {consultation.label}
          </a>
        </nav>
      </header>
      <main className="main" id="main" tabIndex={-1}>
        <Outlet />
      </main>
      <footer className="footer on-dark">
        <Link to="/" className="brand">
          <img src={logo.horizontalWhite} alt={BRAND_NAME} width="160" height="27" />
        </Link>
        {/* The ready-made HTML has the build's year, which can differ. */}
        <p className="footer-note" suppressHydrationWarning>
          © {new Date().getFullYear()} {BRAND_NAME}
        </p>
        <p className="footer-note">
          {apiStatusLabel}: {api}
        </p>
      </footer>
    </div>
  );
}
