import { Link, NavLink, Outlet } from "react-router";
import { ApiError, getMe } from "@/api/client";
import { useLoad } from "@/hooks/useLoad";

export function Layout() {
  const { data: me, error } = useLoad(getMe);

  return (
    <div className="layout">
      <header className="header">
        <Link to="/" className="brand">
          Consultancy staff
        </Link>
        <nav aria-label="Dashboards">
          <NavLink to="/leads">Leads</NavLink>
        </nav>
        {me && <span className="muted me">{me.email}</span>}
      </header>
      <main className="main">
        {me ? (
          <Outlet context={me.email} />
        ) : error instanceof ApiError && error.status === 403 ? (
          <section>
            <h1>Staff only</h1>
            <p>Sign in with a staff account to use these dashboards.</p>
          </section>
        ) : error ? (
          <p role="alert">The dashboards couldn’t be loaded. Try again in a moment.</p>
        ) : (
          <p className="muted">Loading…</p>
        )}
      </main>
    </div>
  );
}
