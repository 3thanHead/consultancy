-- Each agents chat session's running token total (#571): every run in one
-- thread of the agents chat app, added to after every model call.
CREATE TABLE sessions (
    id            text        PRIMARY KEY CHECK (id ~ '^[A-Za-z0-9-]{8,64}$'),
    agent         text        NOT NULL CHECK (agent <> ''),
    -- Who ran it, as the gateway says; empty when the service is called directly.
    staff         text        NOT NULL DEFAULT '',
    -- The AGENTS_MODEL setting of the last model call.
    model         text        NOT NULL,
    input_tokens  bigint      NOT NULL DEFAULT 0 CHECK (input_tokens >= 0),
    output_tokens bigint      NOT NULL DEFAULT 0 CHECK (output_tokens >= 0),
    model_calls   bigint      NOT NULL DEFAULT 0 CHECK (model_calls >= 0),
    started_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX sessions_updated_at ON sessions (updated_at DESC);
