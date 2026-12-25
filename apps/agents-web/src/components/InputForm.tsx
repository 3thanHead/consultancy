import { useId, useState, type FormEvent, type ReactNode } from "react";
import type { Schema } from "@/api/client";
import {
  emptyValues,
  fieldKind,
  label,
  toInput,
  type Row,
  type Value,
  type Values,
} from "@/schema";

interface Props {
  input: Schema;
  running: boolean;
  onRun: (input: Record<string, unknown>) => void;
  onStop: () => void;
}

// InputForm is a form built from an agent's input schema, for an agent that
// doesn't take a message. Fields left empty use the agent's defaults.
export function InputForm({ input, running, onRun, onStop }: Props) {
  const [values, setValues] = useState<Values>(() => emptyValues(input));
  const [error, setError] = useState<string>();
  const required = new Set(input.required);
  // A required field is never folded away: the form couldn't be sent.
  const fields = Object.entries(input.properties ?? {});
  const advanced = (name: string, s: Schema) => s["x-advanced"] === true && !required.has(name);
  const field = ([name, schema]: [string, Schema]) => (
    <Field
      key={name}
      name={name}
      schema={schema}
      required={required.has(name)}
      value={values[name]!}
      onChange={(v) => setValues((old) => ({ ...old, [name]: v }))}
    />
  );
  const more = fields.filter(([name, s]) => advanced(name, s));

  const submit = (e: FormEvent) => {
    e.preventDefault();
    try {
      setError(undefined);
      onRun(toInput(input, values));
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  return (
    <form className="input-form" onSubmit={submit} aria-label="Input">
      {fields.filter(([name, s]) => !advanced(name, s)).map(field)}
      {more.length > 0 && (
        <details className="more">
          <summary>More options</summary>
          <div className="more-fields">{more.map(field)}</div>
        </details>
      )}
      {error && <p role="alert">{error}</p>}
      <div className="actions">
        {running ? (
          <button type="button" onClick={onStop}>
            Stop
          </button>
        ) : (
          <button type="submit">Run</button>
        )}
      </div>
    </form>
  );
}

interface FieldProps {
  name: string;
  schema: Schema;
  required: boolean;
  value: Value;
  onChange: (v: Value) => void;
}

function Field({ name, schema, required, value, onChange }: FieldProps) {
  const id = useId();
  const text = label(name);
  const hintId = schema.description ? `${id}-hint` : undefined;
  const hint = schema.description && (
    <small id={hintId} className="hint">
      {schema.description}
    </small>
  );

  switch (fieldKind(schema)) {
    case "checkbox":
      return (
        <div className="field">
          <label className="check">
            <input
              type="checkbox"
              checked={value as boolean}
              onChange={(e) => onChange(e.target.checked)}
            />
            {text}
          </label>
          {hint}
        </div>
      );
    case "choices": {
      const chosen = value as string[];
      return (
        <fieldset className="field">
          <legend>{text}</legend>
          {hint}
          {(schema.items?.enum ?? []).map(String).map((option) => (
            <label key={option} className="check">
              <input
                type="checkbox"
                checked={chosen.includes(option)}
                onChange={(e) =>
                  onChange(
                    e.target.checked ? [...chosen, option] : chosen.filter((c) => c !== option),
                  )
                }
              />
              {option}
            </label>
          ))}
        </fieldset>
      );
    }
    case "rows":
      return (
        <Rows name={text} schema={schema} rows={value as Row[]} onChange={onChange} hint={hint} />
      );
  }

  return (
    <div className="field">
      <label htmlFor={id}>
        {text}
        {required && <span aria-hidden> *</span>}
      </label>
      <Input
        schema={schema}
        value={value as string}
        onChange={onChange}
        attrs={{ id, required, "aria-describedby": hintId }}
      />
      {hint}
    </div>
  );
}

interface InputProps {
  schema: Schema;
  value: string;
  onChange: (v: string) => void;
  // attrs go on the control: its id, and whether it's required.
  attrs: { id: string; required: boolean; "aria-describedby"?: string };
}

function Input({ schema, value: text, onChange, attrs }: InputProps) {
  switch (fieldKind(schema)) {
    case "select":
      return (
        <select {...attrs} value={text} onChange={(e) => onChange(e.target.value)}>
          {!attrs.required && <option value="">Default</option>}
          {(schema.enum ?? []).map(String).map((option) => (
            <option key={option} value={option}>
              {option}
            </option>
          ))}
        </select>
      );
    case "number":
      return (
        <input
          type="number"
          {...attrs}
          min={schema.minimum}
          max={schema.maximum}
          step={schema.type === "integer" ? 1 : "any"}
          value={text}
          onChange={(e) => onChange(e.target.value)}
        />
      );
    case "longtext":
      return (
        <textarea
          rows={3}
          {...attrs}
          maxLength={schema.maxLength}
          value={text}
          onChange={(e) => onChange(e.target.value)}
        />
      );
    case "json":
      return (
        <textarea
          rows={3}
          {...attrs}
          placeholder="As JSON"
          value={text}
          onChange={(e) => onChange(e.target.value)}
        />
      );
    case "list":
      return (
        <input
          type="text"
          {...attrs}
          placeholder="Separate them with commas"
          value={text}
          onChange={(e) => onChange(e.target.value)}
        />
      );
    default:
      return (
        <input
          type="text"
          {...attrs}
          maxLength={schema.maxLength}
          value={text}
          onChange={(e) => onChange(e.target.value)}
        />
      );
  }
}

interface RowsProps {
  name: string;
  schema: Schema;
  rows: Row[];
  onChange: (rows: Row[]) => void;
  hint: ReactNode;
}

// Rows edits a list of objects whose fields are all strings, a row each.
function Rows({ name, schema, rows, onChange, hint }: RowsProps) {
  const fields = Object.entries(schema.items?.properties ?? {});
  const full = schema.maxItems !== undefined && rows.length >= schema.maxItems;
  const blank = () => Object.fromEntries(fields.map(([f]) => [f, ""]));
  const set = (i: number, field: string, v: string) =>
    onChange(rows.map((row, j) => (j === i ? { ...row, [field]: v } : row)));

  return (
    <fieldset className="field">
      <legend>{name}</legend>
      {hint}
      {rows.map((row, i) => (
        <div key={i} className="row">
          {fields.map(([field, s]) => (
            <label key={field}>
              <span>
                {label(field)} {i + 1}
              </span>
              <input
                type="text"
                maxLength={s.maxLength}
                value={row[field] ?? ""}
                onChange={(e) => set(i, field, e.target.value)}
              />
            </label>
          ))}
          <button type="button" onClick={() => onChange(rows.filter((_, j) => j !== i))}>
            Remove {i + 1}
          </button>
        </div>
      ))}
      <button type="button" disabled={full} onClick={() => onChange([...rows, blank()])}>
        Add to {name.toLowerCase()}
      </button>
    </fieldset>
  );
}
