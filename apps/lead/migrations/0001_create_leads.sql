-- Leads, with the company and the person behind each one. Stage history and
-- the list of stages come with #92.
CREATE TABLE companies (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text        NOT NULL CHECK (name <> ''),
    domain     text        UNIQUE CHECK (domain = lower(domain)),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE contacts (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid        REFERENCES companies (id),
    name       text        NOT NULL CHECK (name <> ''),
    email      text        UNIQUE CHECK (email = lower(email)),
    phone      text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE leads (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid        REFERENCES companies (id),
    contact_id uuid        REFERENCES contacts (id),
    source     text        NOT NULL CHECK (source IN ('research_agent', 'web_plugin', 'contact_us', 'manual')),
    stage      text        NOT NULL DEFAULT 'new',
    notes      text        NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (company_id IS NOT NULL OR contact_id IS NOT NULL)
);

CREATE INDEX contacts_company_id ON contacts (company_id);
CREATE INDEX leads_company_id ON leads (company_id);
CREATE INDEX leads_contact_id ON leads (contact_id);
CREATE INDEX leads_stage_created_at ON leads (stage, created_at DESC);
