-- +goose Up
-- Workflow runs and their history.
CREATE TABLE workflows.workflow_runs (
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
CREATE TABLE workflows.workflow_transitions (
    run_id      text        NOT NULL REFERENCES workflows.workflow_runs (id) ON DELETE CASCADE,
    seq         integer     NOT NULL,
    step        text        NOT NULL,
    from_status text        NOT NULL,
    to_status   text        NOT NULL,
    actor       text        NOT NULL,
    reason      text        NOT NULL,
    at          timestamptz NOT NULL,
    PRIMARY KEY (run_id, seq)
);

-- +goose Down
DROP TABLE workflows.workflow_transitions;
DROP TABLE workflows.workflow_runs;
