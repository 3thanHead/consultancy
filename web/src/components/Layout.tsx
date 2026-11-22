import { Link, Outlet } from "react-router";

export function Layout() {
  return (
    <div className="layout">
      <header className="header">
        <Link to="/" className="brand">
          Auto Consultant
        </Link>
      </header>
      <main className="main">
        <Outlet />
      </main>
    </div>
  );
}
