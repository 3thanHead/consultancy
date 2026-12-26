import { type FormEvent, useEffect, useRef, useState } from "react";
import { Link } from "react-router";
import { ApiError, intakeFieldErrors, submitIntake } from "@/api/client";
import {
  consultationPage as copy,
  type FieldCopy,
  type IntakeField,
  intakeFields,
  type IntakeValues,
  validateIntake,
} from "@/content/consultation";
import { CONTACT_EMAIL } from "@/content/site";
import { useHydrated } from "@/hooks/useHydrated";

type Errors = Partial<Record<IntakeField, string>>;
type State = "editing" | "sending" | "sent";
// A problem sending that isn't about one field.
type Failure = "failed" | "tooMany" | null;

const empty: IntakeValues = {
  name: "",
  email: "",
  company: "",
  website: "",
  phone: "",
  workflow: "",
};

export function ConsultationPage() {
  const hydrated = useHydrated();
  const [values, setValues] = useState(empty);
  const [trap, setTrap] = useState("");
  const [errors, setErrors] = useState<Errors>({});
  const [failure, setFailure] = useState<Failure>(null);
  const [state, setState] = useState<State>("editing");
  const summary = useRef<HTMLDivElement>(null);
  const done = useRef<HTMLHeadingElement>(null);

  // Move focus to what changed, so keyboard and screen reader users hear it.
  useEffect(() => {
    if (state === "sent") done.current?.focus();
  }, [state]);

  const showProblems = (next: Errors, nextFailure: Failure) => {
    setErrors(next);
    setFailure(nextFailure);
    // Wait for the summary to render before focusing it.
    requestAnimationFrame(() => summary.current?.focus());
  };

  const onSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (state === "sending") return;
    const found = validateIntake(values);
    if (Object.keys(found).length > 0) {
      showProblems(found, null);
      return;
    }
    setState("sending");
    try {
      await submitIntake({ ...values, nickname: trap });
      setState("sent");
    } catch (err) {
      setState("editing");
      const fields = intakeFieldErrors(err);
      if (fields && Object.keys(fields).length > 0) showProblems(fields, null);
      else showProblems({}, err instanceof ApiError && err.status === 429 ? "tooMany" : "failed");
    }
  };

  if (state === "sent") {
    return (
      <section className="consultation" aria-labelledby="done-title">
        <h1 id="done-title" ref={done} tabIndex={-1}>
          {copy.done.title}
        </h1>
        <p>{copy.done.body}</p>
        <Link className="button-primary" to="/">
          {copy.done.home}
        </Link>
      </section>
    );
  }

  const problems = intakeFields.filter((f) => errors[f]);

  return (
    <section className="consultation" aria-labelledby="consultation-title">
      <h1 id="consultation-title">{copy.title}</h1>
      <p className="consultation-lead">{copy.lead}</p>

      <div
        ref={summary}
        tabIndex={-1}
        className="form-summary"
        hidden={problems.length === 0 && !failure}
      >
        {failure ? (
          <p>
            {copy[failure]} <a href={`mailto:${CONTACT_EMAIL}`}>{CONTACT_EMAIL}</a>.
          </p>
        ) : (
          <>
            <p>{copy.errorSummary}</p>
            <ul>
              {problems.map((f) => (
                <li key={f}>
                  <a
                    href={`#intake-${f}`}
                    onClick={(e) => {
                      e.preventDefault();
                      document.getElementById(`intake-${f}`)?.focus();
                    }}
                  >
                    {errors[f]}
                  </a>
                </li>
              ))}
            </ul>
          </>
        )}
      </div>

      <form className="intake-form" noValidate onSubmit={onSubmit} aria-busy={state === "sending"}>
        <p className="muted">{copy.required}</p>
        {intakeFields.map((field) => {
          const f: FieldCopy = copy.fields[field];
          const id = `intake-${field}`;
          const error = errors[field];
          const describedBy =
            [f.hint && `${id}-hint`, error && `${id}-error`].filter(Boolean).join(" ") || undefined;
          const common = {
            id,
            name: field,
            value: values[field],
            maxLength: f.max,
            autoComplete: f.autoComplete,
            required: Boolean(f.required),
            // React would clear anything typed before it runs.
            readOnly: !hydrated,
            "aria-invalid": error ? true : undefined,
            "aria-describedby": describedBy,
            onChange: (e: { target: { value: string } }) =>
              setValues((v) => ({ ...v, [field]: e.target.value })),
          };
          return (
            <div className="form-field" key={field} data-invalid={error ? "" : undefined}>
              <label htmlFor={id}>
                {f.label}
                {!f.required && <span className="form-optional"> {copy.optional}</span>}
              </label>
              {f.hint && (
                <p className="form-hint" id={`${id}-hint`}>
                  {f.hint}
                </p>
              )}
              {error && (
                <p className="form-error" id={`${id}-error`}>
                  {error}
                </p>
              )}
              {field === "workflow" ? (
                <textarea rows={6} {...common} />
              ) : (
                <input
                  type={field === "email" ? "email" : field === "phone" ? "tel" : "text"}
                  inputMode={field === "website" ? "url" : undefined}
                  {...common}
                />
              )}
            </div>
          );
        })}

        <div className="trap" aria-hidden="true">
          <label htmlFor="intake-nickname">{copy.trapLabel}</label>
          <input
            id="intake-nickname"
            name="nickname"
            tabIndex={-1}
            autoComplete="off"
            value={trap}
            onChange={(e) => setTrap(e.target.value)}
          />
        </div>

        <noscript>
          <p>
            {copy.noScript} <a href={`mailto:${CONTACT_EMAIL}`}>{CONTACT_EMAIL}</a>.
          </p>
        </noscript>

        {/* Off until React runs: before that, the browser would send the form
            itself and put what was typed in the page's address. */}
        <button
          className="button-primary"
          type="submit"
          disabled={!hydrated || state === "sending"}
        >
          {state === "sending" ? copy.sending : copy.submit}
        </button>
      </form>

      <p className="muted consultation-note">
        {copy.emailNote} <a href={`mailto:${CONTACT_EMAIL}`}>{CONTACT_EMAIL}</a>.
      </p>
    </section>
  );
}
