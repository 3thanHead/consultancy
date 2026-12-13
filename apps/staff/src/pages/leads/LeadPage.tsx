import { useCallback, useState, type FormEvent } from "react";
import { Link, useParams } from "react-router";
import {
  ApiError,
  assignLead,
  getLead,
  getLeadHistory,
  listOwners,
  moveLead,
  type LeadChange,
} from "@/api/client";
import { useLoad } from "@/hooks/useLoad";
import { useMyEmail } from "@/hooks/useMyEmail";
import { formatTime, label, leadName, needsReason, SOURCES, STAGES } from "./labels";

export function LeadPage() {
  const { id = "" } = useParams();
  // A new lead starts with fresh forms.
  return <LeadDetails key={id} id={id} />;
}

function LeadDetails({ id }: { id: string }) {
  const me = useMyEmail();
  const { data, error, reload } = useLoad(
    useCallback(
      () =>
        Promise.all([getLead(id), getLeadHistory(id)]).then(([lead, history]) => ({
          lead,
          history,
        })),
      [id],
    ),
  );
  const { data: owners } = useLoad(listOwners);
  const [stage, setStage] = useState("");
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState("");

  const save = async (form: HTMLFormElement | null, change: () => Promise<unknown>) => {
    setSaving(true);
    setSaveError("");
    try {
      await change();
      form?.reset();
      setStage("");
    } catch (e) {
      setSaveError(e instanceof ApiError ? e.message : "the service can’t be reached");
    } finally {
      setSaving(false);
      reload(); // also after a refusal: someone else may have changed the lead
    }
  };

  if (error instanceof ApiError && error.status === 404) {
    return (
      <section>
        <h1>Lead not found</h1>
        <Link to="/leads">All leads</Link>
      </section>
    );
  }
  if (error) return <p role="alert">The lead couldn’t be loaded. Try again in a moment.</p>;
  if (!data) return <p className="muted">Loading…</p>;
  const { lead, history } = data;

  const move = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const form = e.currentTarget;
    const reason = String(new FormData(form).get("reason") ?? "");
    void save(form, () => moveLead(id, stage, reason));
  };
  const assign = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const form = e.currentTarget;
    void save(form, () => assignLead(id, String(new FormData(form).get("owner") ?? "")));
  };

  return (
    <section>
      <Link to="/leads">All leads</Link>
      <h1>{leadName(lead)}</h1>
      <dl>
        <dt>Stage</dt>
        <dd>{label(STAGES, lead.stage)}</dd>
        <dt>Owner</dt>
        <dd>{lead.owner || "Nobody"}</dd>
        <dt>Company</dt>
        <dd>
          {lead.company?.name ?? "–"}
          {lead.company?.domain && ` (${lead.company.domain})`}
        </dd>
        <dt>Email</dt>
        <dd>
          {lead.contact?.email ? (
            <a href={`mailto:${lead.contact.email}`}>{lead.contact.email}</a>
          ) : (
            "–"
          )}
        </dd>
        <dt>Phone</dt>
        <dd>{lead.contact?.phone ?? "–"}</dd>
        <dt>Source</dt>
        <dd>{label(SOURCES, lead.source)}</dd>
        <dt>Added</dt>
        <dd>{formatTime(lead.created_at)}</dd>
        <dt>Notes</dt>
        <dd className="notes">{lead.notes || "–"}</dd>
      </dl>

      {saveError && <p role="alert">That wasn’t saved: {saveError}</p>}

      <h2>Assign</h2>
      <form onSubmit={assign} className="actions">
        <label>
          Staff email
          <input type="email" name="owner" list="owners" maxLength={200} required />
        </label>
        <datalist id="owners">
          {owners?.map((o) => (
            <option key={o} value={o} />
          ))}
        </datalist>
        <button disabled={saving}>Assign</button>
        {lead.owner !== me && (
          <button
            type="button"
            disabled={saving}
            onClick={() => void save(null, () => assignLead(id, me))}
          >
            Assign to me
          </button>
        )}
        {lead.owner && (
          <button
            type="button"
            disabled={saving}
            onClick={() => void save(null, () => assignLead(id, ""))}
          >
            Unassign
          </button>
        )}
      </form>

      <h2>Move to another stage</h2>
      {lead.next_stages.length === 0 ? (
        <p>This lead is {label(STAGES, lead.stage).toLowerCase()}, which is final.</p>
      ) : (
        <form onSubmit={move} className="actions">
          <label>
            New stage
            <select required value={stage} onChange={(e) => setStage(e.target.value)}>
              <option value="">Choose…</option>
              {lead.next_stages.map((s) => (
                <option key={s} value={s}>
                  {label(STAGES, s)}
                </option>
              ))}
            </select>
          </label>
          <label>
            {needsReason(stage) ? "Reason" : "Reason (optional)"}
            <input name="reason" maxLength={1000} required={needsReason(stage)} />
          </label>
          <button disabled={saving}>Move</button>
        </form>
      )}

      <h2>History</h2>
      {history.length === 0 ? (
        <p>No changes yet.</p>
      ) : (
        <ol className="history" aria-label="History" reversed>
          {history.toReversed().map((c, i) => (
            <li key={history.length - i}>
              {describe(c)}
              {c.reason && <q>{c.reason}</q>}
              <span className="muted">
                {c.actor === "unauthenticated" ? "Automatic" : c.actor}, {formatTime(c.changed_at)}
              </span>
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}

function describe(c: LeadChange) {
  if (c.field === "owner") return c.to ? `Assigned to ${c.to}` : `Unassigned from ${c.from}`;
  return `Moved from ${label(STAGES, c.from)} to ${label(STAGES, c.to)}`;
}
