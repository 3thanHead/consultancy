-- Who works a lead: a staff member's email, or '' while nobody does.
ALTER TABLE leads ADD COLUMN owner text NOT NULL DEFAULT '' CHECK (owner = lower(owner));
CREATE INDEX leads_owner_created_at ON leads (owner, created_at DESC);

-- One history for every change to a lead, not only its stage.
ALTER TABLE lead_stage_changes RENAME TO lead_changes;
ALTER TABLE lead_changes RENAME COLUMN from_stage TO from_value;
ALTER TABLE lead_changes RENAME COLUMN to_stage TO to_value;
ALTER INDEX lead_stage_changes_lead_id RENAME TO lead_changes_lead_id;
ALTER TABLE lead_changes ADD COLUMN field text NOT NULL DEFAULT 'stage' CHECK (field IN ('stage', 'owner'));
ALTER TABLE lead_changes ALTER COLUMN field DROP DEFAULT;
ALTER TABLE lead_changes DROP CONSTRAINT lead_stage_changes_check;
ALTER TABLE lead_changes ADD CONSTRAINT lead_changes_reason_check
    CHECK (field <> 'stage' OR to_value NOT IN ('declined', 'closed') OR reason <> '');
