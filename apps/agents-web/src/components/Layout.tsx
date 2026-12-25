import { Link, NavLink, Outlet } from "react-router";
import { ApiError, getMe, listAgents } from "@/api/client";
import { useLoad } from "@/hooks/useLoad";

// Layout is the staff-only frame: the agents the agents service offers, to
// pick from, and the chosen agent's page.
export function Layout() {
  const { data: me, error } = useLoad(getMe);

  return (
    <div className="layout">
      <header className="header">
        <Link to="/" className="brand">
          Agents
        </Link>
        {me && <span className="muted me">{me.email}</span>}
      </header>
      {me ? (
        <Agents />
      ) : (
        <main className="main">
          {error instanceof ApiError && error.status === 403 ? (
            <section>
              <h1>Staff only</h1>
              <p>Sign in with a staff account to talk to the agents.</p>
            </section>
          ) : error ? (
            <p role="alert">The app couldn’t be loaded. Try again in a moment.</p>
          ) : (
            <p className="muted">Loading…</p>
          )}
        </main>
      )}
    </div>
  );
}

function Agents() {
  const { data: agents, error } = useLoad(listAgents);

  return (
    <div className="body">
      <nav className="agents" aria-label="Agents">
        {agents?.map((a) => (
          <NavLink key={a.name} to={`/${encodeURIComponent(a.name)}`}>
            <strong>{a.name}</strong>
            <span className="muted">{a.description}</span>
          </NavLink>
        ))}
        {agents?.length === 0 && <p className="muted">The agents service has no agents.</p>}
      </nav>
      <main className="main">
        {agents ? (
          <Outlet context={agents} />
        ) : error ? (
          <p role="alert">The agents couldn’t be loaded. Is the agents service running?</p>
        ) : (
          <p className="muted">Loading…</p>
        )}
      </main>
    </div>
  );
}
