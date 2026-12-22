import { Link, Outlet } from "react-router";
import { BRAND_NAME, logo } from "@/brand/assets";

export function Layout() {
  return (
    <div className="layout">
      <a className="skip-link" href="#main">
        Skip to content
      </a>
      <header className="header">
        <Link to="/" className="brand">
          <img src={logo.horizontalNavy} alt={BRAND_NAME} width="216" height="37" />
        </Link>
      </header>
      <main className="main" id="main" tabIndex={-1}>
        <Outlet />
      </main>
      <footer className="footer on-dark">
        <Link to="/" className="brand">
          <img src={logo.horizontalWhite} alt={BRAND_NAME} width="160" height="27" />
        </Link>
        <p className="footer-note">
          © {new Date().getFullYear()} {BRAND_NAME}
        </p>
      </footer>
    </div>
  );
}
