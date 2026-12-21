// Turning an agent's input schema into a chat box or a form, and a form's
// values back into the agent's input.
import type { Schema } from "@/api/client";

// An agent whose input has a "message" string gets a chat box; any other
// gets a form.
export const isChat = (input: Schema) => input.properties?.message?.type === "string";

// label turns a field name into words: "max_leads" is "Max leads".
export function label(name: string) {
  const words = name.replace(/_/g, " ").trim();
  return words.charAt(0).toUpperCase() + words.slice(1);
}

export type FieldKind =
  | "text" // a string
  | "longtext" // a long string
  | "select" // one of an enum
  | "number"
  | "checkbox"
  | "choices" // a list of strings from an enum
  | "list" // a list of strings, comma separated
  | "rows" // a list of objects whose fields are all strings
  | "json"; // anything else, typed as JSON

// A string allowed to be longer than this gets a text area.
const LONG_TEXT = 200;

export function fieldKind(s: Schema): FieldKind {
  switch (s.type) {
    case "string":
      if (s.enum?.length) return "select";
      return (s.maxLength ?? Infinity) > LONG_TEXT ? "longtext" : "text";
    case "integer":
    case "number":
      return "number";
    case "boolean":
      return "checkbox";
    case "array": {
      const items = s.items;
      if (items?.type === "string") return items.enum?.length ? "choices" : "list";
      const fields = Object.values(items?.properties ?? {});
      if (items?.type === "object" && fields.length && fields.every((f) => f.type === "string"))
        return "rows";
      return "json";
    }
  }
  return "json";
}

export type Row = Record<string, string>;
// A field's value as the form holds it.
export type Value = string | boolean | string[] | Row[];
export type Values = Record<string, Value>;

// emptyValue is a field's value before anything is entered.
export function emptyValue(s: Schema): Value {
  switch (fieldKind(s)) {
    case "checkbox":
      return false;
    case "choices":
      return [];
    case "rows":
      return [];
    default:
      return "";
  }
}

export const emptyValues = (input: Schema): Values =>
  Object.fromEntries(Object.entries(input.properties ?? {}).map(([k, s]) => [k, emptyValue(s)]));

// toInput turns a form's values into the agent's input. Fields left empty
// are left out, so the agent uses its defaults. It throws an Error naming
// the field when a value can't be read.
export function toInput(input: Schema, values: Values): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const [name, s] of Object.entries(input.properties ?? {})) {
    const v = values[name];
    if (v === undefined) continue;
    switch (fieldKind(s)) {
      case "checkbox":
        if (v === true) out[name] = true;
        break;
      case "number": {
        const text = String(v).trim();
        if (!text) break;
        const n = Number(text);
        if (!Number.isFinite(n) || (s.type === "integer" && !Number.isInteger(n)))
          throw new Error(
            `${label(name)} must be a ${s.type === "integer" ? "whole " : ""}number.`,
          );
        out[name] = n;
        break;
      }
      case "choices":
        if ((v as string[]).length) out[name] = v;
        break;
      case "list": {
        const items = String(v)
          .split(",")
          .map((item) => item.trim())
          .filter(Boolean);
        if (items.length) out[name] = items;
        break;
      }
      case "rows": {
        const rows = (v as Row[])
          .map((row) => Object.fromEntries(Object.entries(row).map(([k, x]) => [k, x.trim()])))
          .filter((row) => Object.values(row).some(Boolean));
        if (rows.length) out[name] = rows;
        break;
      }
      case "json": {
        const text = String(v).trim();
        if (!text) break;
        try {
          out[name] = JSON.parse(text);
        } catch {
          throw new Error(`${label(name)} must be JSON.`);
        }
        break;
      }
      default: {
        const text = String(v).trim();
        if (text) out[name] = text;
      }
    }
  }
  return out;
}
