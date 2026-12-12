import { useCallback, type FormEvent } from "react";
import { Link, useSearchParams } from "react-router";
import { LEADS_LIMIT, listLeads, listOwners } from "@/api/client";
import { useLoad } from "@/hooks/useLoad";
import { useMyEmail } from "@/hooks/useMyEmail";
import { formatTime, label, leadName, SOURCES, STAGES } from "./labels";

const FILTERS = ["q", "source", "stage", "owner"];

// The filters live in the URL, so a filtered list can be shared and Back works.
export function LeadsPage() {
  const me = useMyEmail();
  const [params, setParams] = useSearchParams();
  const query = new URLSearchParams(
    FILTERS.flatMap((name) => {
      const value = params.get(name);
      return value ? [[name, value]] : [];
    }),
  ).toString();

  const { data: leads, error } = useLoad(
    useCallback(() => listLeads(new URLSearchParams(query)), [query]),
  );
  const { data: owners } = useLoad(listOwners);

  const set = (name: string, value: string) =>
    setParams((old) => {
      const next = new URLSearchParams(old);
      if (value) next.set(name, value);
      else next.delete(name);
      return next;
    });

  const search = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    set("q", String(new FormData(e.currentTarget).get("q") ?? "").trim());
  };

  const owner = params.get("owner") ?? "";
  const others = [...new Set([...(owners ?? []), owner])].filter(
    (o) => o && o !== "none" && o !== me,
  );

  return (
    <section>
      <h1>Leads</h1>
      <div className="filters">
        <form role="search" onSubmit={search}>
          <label>
            Search
            <input
              key={params.get("q")}
              type="search"
              name="q"
              maxLength={200}
              placeholder="Name, company or email"
              defaultValue={params.get("q") ?? ""}
            />
          </label>
          <button>Search</button>
        </form>
        <Filter name="Source" options={SOURCES} value={params.get("source")} set={set} />
        <Filter name="Stage" options={STAGES} value={params.get("stage")} set={set} />
        <Filter
          name="Owner"
          options={{
            [me]: "Me",
            none: "Nobody",
            ...Object.fromEntries(others.map((o) => [o, o])),
          }}
          value={owner}
          set={set}
        />
        {query && <Link to="/leads">Clear filters</Link>}
      </div>

      {error ? (
        <p role="alert">
          The leads couldn’t be loaded{error instanceof Error && `: ${error.message}`}
        </p>
      ) : !leads ? (
        <p className="muted">Loading…</p>
      ) : leads.length === 0 ? (
        <p>{query ? "No leads match these filters." : "No leads yet."}</p>
      ) : (
        <>
          <div className="scroll">
            <table>
              <thead>
                <tr>
                  <th>Lead</th>
                  <th>Company</th>
                  <th>Source</th>
                  <th>Stage</th>
                  <th>Owner</th>
                  <th>Added</th>
                </tr>
              </thead>
              <tbody>
                {leads.map((lead) => (
                  <tr key={lead.id}>
                    <td>
                      <Link to={`/leads/${lead.id}`}>{leadName(lead)}</Link>
                    </td>
                    <td>{lead.company?.name ?? "–"}</td>
                    <td>{label(SOURCES, lead.source)}</td>
                    <td>{label(STAGES, lead.stage)}</td>
                    <td>{lead.owner || "Nobody"}</td>
                    <td>{formatTime(lead.created_at)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {leads.length === LEADS_LIMIT && (
            <p className="muted">
              Showing the newest {LEADS_LIMIT}. Use the filters to find others.
            </p>
          )}
        </>
      )}
    </section>
  );
}

function Filter(props: {
  name: string;
  options: Record<string, string>;
  value: string | null;
  set: (name: string, value: string) => void;
}) {
  return (
    <label>
      {props.name}
      <select
        value={props.value ?? ""}
        onChange={(e) => props.set(props.name.toLowerCase(), e.target.value)}
      >
        <option value="">Any</option>
        {Object.entries(props.options).map(([value, text]) => (
          <option key={value} value={value}>
            {text}
          </option>
        ))}
      </select>
    </label>
  );
}
