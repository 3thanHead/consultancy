-- The stages a lead moves through (services/lead/internal/lead/stage.go), and
-- every move it made. Rows are only ever added to lead_stage_changes.
ALTER TABLE leads ADD CONSTRAINT leads_stage_check CHECK (stage IN (
    'new', 'contacted', 'qualified', 'discovery', 'proposal', 'agreement', 'won', 'declined', 'closed'));

CREATE TABLE lead_stage_changes (
    id         bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    lead_id    uuid        NOT NULL REFERENCES leads (id) ON DELETE CASCADE,
    from_stage text        NOT NULL,
    to_stage   text        NOT NULL,
    reason     text        NOT NULL DEFAULT '',
    actor      text        NOT NULL,
    changed_at timestamptz NOT NULL DEFAULT now(),
    CHECK (to_stage NOT IN ('declined', 'closed') OR reason <> '')
);

CREATE INDEX lead_stage_changes_lead_id ON lead_stage_changes (lead_id, id);
