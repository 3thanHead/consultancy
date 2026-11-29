-- Workflow runs and their history. Applied at startup with IF NOT EXISTS
-- until migrations land (#177).
CREATE TABLE IF NOT EXISTS workflow_runs (
    id         text PRIMARY KEY,
    workflow   text        NOT NULL,
    status     text        NOT NULL,
    actor      text        NOT NULL,
    inputs     jsonb       NOT NULL,
    outputs    jsonb,
    steps      jsonb       NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);

-- One row per status change of a run, or (with step) of one of its steps.
-- Rows are only ever added.
CREATE TABLE IF NOT EXISTS workflow_transitions (
    run_id      text        NOT NULL REFERENCES workflow_runs (id) ON DELETE CASCADE,
    seq         integer     NOT NULL,
    step        text        NOT NULL,
    from_status text        NOT NULL,
    to_status   text        NOT NULL,
    actor       text        NOT NULL,
    reason      text        NOT NULL,
    at          timestamptz NOT NULL,
    PRIMARY KEY (run_id, seq)
);
