// Package postgres keeps leads in the lead database, which `make migrate`
// creates (services/lead/migrations).
package postgres

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/3thanHead/consultancy/pkg/config"
	"github.com/3thanHead/consultancy/services/lead/internal/lead"
)

// Database is the service's database on the server in DATABASE_URL, whatever
// database that URL names: each service has its own.
const Database = "lead"

// connectTimeout bounds the first connection: Neon takes a few seconds to
// wake a database that has scaled to zero.
const connectTimeout = 30 * time.Second

// Store is a lead.Store in Postgres.
type Store struct {
	db *pgxpool.Pool
}

var _ lead.Store = (*Store)(nil)

// Open connects to the lead database on the server at url. It fails if the
// database hasn't been migrated. Errors never include the URL, which holds
// the password.
func Open(ctx context.Context, url config.Secret) (*Store, error) {
	return open(ctx, url, Database)
}

func open(ctx context.Context, url config.Secret, database string) (*Store, error) {
	if !url.IsSet() {
		return nil, errors.New("DATABASE_URL is not set")
	}
	cfg, err := pgxpool.ParseConfig(url.Reveal())
	if err != nil {
		return nil, errors.New("DATABASE_URL is not a valid Postgres connection string")
	}
	cfg.ConnConfig.Database = database

	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect to Postgres: %w", err)
	}
	var migrated bool
	// The table the newest migration adds.
	err = db.QueryRow(ctx, `SELECT to_regclass('lead_changes') IS NOT NULL`).Scan(&migrated)
	var pgErr *pgconn.PgError
	const noSuchDatabase = "3D000"
	if (err == nil && !migrated) || (errors.As(err, &pgErr) && pgErr.Code == noSuchDatabase) {
		db.Close()
		return nil, fmt.Errorf("the %s database is missing migrations: run `make migrate`", database)
	}
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to Postgres: %w", err)
	}
	return &Store{db: db}, nil
}

// Close closes every connection.
func (s *Store) Close() { s.db.Close() }

// Ping checks that the database answers.
func (s *Store) Ping(ctx context.Context) error { return s.db.Ping(ctx) }

// Create implements lead.Store.
func (s *Store) Create(ctx context.Context, n lead.New) (lead.Lead, error) {
	var id string
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var companyID, contactID *string
		// The no-op updates make RETURNING give the existing row's id.
		if c := n.Company; c != nil {
			if err := tx.QueryRow(ctx, `
				INSERT INTO companies (name, domain) VALUES ($1, NULLIF($2, ''))
				ON CONFLICT (domain) DO UPDATE SET domain = EXCLUDED.domain
				RETURNING id`, c.Name, c.Domain).Scan(&companyID); err != nil {
				return fmt.Errorf("save company: %w", err)
			}
		}
		if c := n.Contact; c != nil {
			if err := tx.QueryRow(ctx, `
				INSERT INTO contacts (company_id, name, email, phone)
				VALUES ($1, $2, NULLIF($3, ''), NULLIF($4, ''))
				ON CONFLICT (email) DO UPDATE SET phone = COALESCE(contacts.phone, EXCLUDED.phone)
				RETURNING id`, companyID, c.Name, c.Email, c.Phone).Scan(&contactID); err != nil {
				return fmt.Errorf("save contact: %w", err)
			}
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO leads (company_id, contact_id, source, stage, notes)
			VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			companyID, contactID, n.Source, lead.StageNew, n.Notes).Scan(&id); err != nil {
			return fmt.Errorf("save lead: %w", err)
		}
		return nil
	})
	if err != nil {
		return lead.Lead{}, err
	}
	return s.Get(ctx, id)
}

const selectLeads = `
	SELECT l.id, l.source, l.stage, l.owner, l.notes, l.created_at, l.updated_at,
		co.id, co.name, co.domain, ct.id, ct.name, ct.email, ct.phone
	FROM leads l
	LEFT JOIN companies co ON co.id = l.company_id
	LEFT JOIN contacts ct ON ct.id = l.contact_id `

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// Get implements lead.Store.
func (s *Store) Get(ctx context.Context, id string) (lead.Lead, error) {
	if !uuidPattern.MatchString(id) { // Postgres would reject it
		return lead.Lead{}, lead.ErrNotFound
	}
	rows, err := s.db.Query(ctx, selectLeads+`WHERE l.id = $1`, id)
	if err != nil {
		return lead.Lead{}, fmt.Errorf("get lead: %w", err)
	}
	l, err := pgx.CollectExactlyOneRow(rows, scanLead)
	if errors.Is(err, pgx.ErrNoRows) {
		return lead.Lead{}, lead.ErrNotFound
	}
	if err != nil {
		return lead.Lead{}, fmt.Errorf("get lead: %w", err)
	}
	return l, nil
}

// List implements lead.Store.
func (s *Store) List(ctx context.Context, f lead.Filter) ([]lead.Lead, error) {
	rows, err := s.db.Query(ctx, selectLeads+`
		WHERE ($1 = '' OR l.source = $1) AND ($2 = '' OR l.stage = $2)
			AND ($3 = '' OR l.owner = $3) AND (NOT $4 OR l.owner = '')
			AND ($5 = '' OR strpos(lower(concat_ws(E'\n', co.name, co.domain, ct.name, ct.email)), $5) > 0)
		ORDER BY l.created_at DESC, l.id LIMIT $6`,
		string(f.Source), string(f.Stage), f.Owner, f.Unassigned, f.Search, f.Limit)
	if err != nil {
		return nil, fmt.Errorf("list leads: %w", err)
	}
	out, err := pgx.CollectRows(rows, scanLead)
	if err != nil {
		return nil, fmt.Errorf("list leads: %w", err)
	}
	return out, nil
}

// Owners implements lead.Store.
func (s *Store) Owners(ctx context.Context) ([]string, error) {
	rows, err := s.db.Query(ctx, `SELECT DISTINCT owner COLLATE "C" FROM leads WHERE owner <> '' ORDER BY 1`)
	if err != nil {
		return nil, fmt.Errorf("list owners: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("list owners: %w", err)
	}
	return out, nil
}

// Move implements lead.Store.
func (s *Store) Move(ctx context.Context, id string, m lead.Move) (lead.Lead, error) {
	return s.change(ctx, id, func(l current) (lead.Change, error) {
		c := lead.Change{Field: lead.FieldStage, From: string(l.stage), To: string(m.To), Reason: m.Reason, Actor: m.Actor}
		if l.stage == m.To {
			return c, nil
		}
		return c, lead.CheckMove(l.stage, m.To)
	})
}

// Assign implements lead.Store.
func (s *Store) Assign(ctx context.Context, id string, a lead.Assignment) (lead.Lead, error) {
	return s.change(ctx, id, func(l current) (lead.Change, error) {
		return lead.Change{Field: lead.FieldOwner, From: l.owner, To: a.Owner, Actor: a.Actor}, nil
	})
}

// current is what a change to a lead starts from.
type current struct {
	stage lead.Stage
	owner string
}

// change makes and records the change that decide returns, unless its From and
// To are the same. The lead is locked meanwhile, so two changes at once can't
// both start from the same values.
func (s *Store) change(ctx context.Context, id string, decide func(current) (lead.Change, error)) (lead.Lead, error) {
	if !uuidPattern.MatchString(id) {
		return lead.Lead{}, lead.ErrNotFound
	}
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var l current
		err := tx.QueryRow(ctx, `SELECT stage, owner FROM leads WHERE id = $1 FOR UPDATE`, id).Scan(&l.stage, &l.owner)
		if errors.Is(err, pgx.ErrNoRows) {
			return lead.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("read lead: %w", err)
		}
		c, err := decide(l)
		if err != nil || c.From == c.To {
			return err
		}
		update := `UPDATE leads SET stage = $2, updated_at = now() WHERE id = $1`
		if c.Field == lead.FieldOwner {
			update = `UPDATE leads SET owner = $2, updated_at = now() WHERE id = $1`
		}
		if _, err := tx.Exec(ctx, update, id, c.To); err != nil {
			return fmt.Errorf("save %s: %w", c.Field, err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO lead_changes (lead_id, field, from_value, to_value, reason, actor)
			VALUES ($1, $2, $3, $4, $5, $6)`, id, c.Field, c.From, c.To, c.Reason, c.Actor); err != nil {
			return fmt.Errorf("record %s change: %w", c.Field, err)
		}
		return nil
	})
	if err != nil {
		return lead.Lead{}, err
	}
	return s.Get(ctx, id)
}

// History implements lead.Store.
func (s *Store) History(ctx context.Context, id string) ([]lead.Change, error) {
	if _, err := s.Get(ctx, id); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `
		SELECT field, from_value, to_value, reason, actor, changed_at
		FROM lead_changes WHERE lead_id = $1 ORDER BY id`, id)
	if err != nil {
		return nil, fmt.Errorf("get lead changes: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (lead.Change, error) {
		var c lead.Change
		err := row.Scan(&c.Field, &c.From, &c.To, &c.Reason, &c.Actor, &c.ChangedAt)
		c.ChangedAt = c.ChangedAt.UTC()
		return c, err
	})
	if err != nil {
		return nil, fmt.Errorf("get lead changes: %w", err)
	}
	return out, nil
}

func scanLead(row pgx.CollectableRow) (lead.Lead, error) {
	var l lead.Lead
	var coID, coName, coDomain, ctID, ctName, ctEmail, ctPhone *string
	if err := row.Scan(&l.ID, &l.Source, &l.Stage, &l.Owner, &l.Notes, &l.CreatedAt, &l.UpdatedAt,
		&coID, &coName, &coDomain, &ctID, &ctName, &ctEmail, &ctPhone); err != nil {
		return lead.Lead{}, err
	}
	l.CreatedAt, l.UpdatedAt = l.CreatedAt.UTC(), l.UpdatedAt.UTC()
	if coID != nil {
		l.Company = &lead.Company{ID: *coID, Name: text(coName), Domain: text(coDomain)}
	}
	if ctID != nil {
		l.Contact = &lead.Contact{ID: *ctID, Name: text(ctName), Email: text(ctEmail), Phone: text(ctPhone)}
	}
	return l, nil
}

// text returns a nullable column's value, or "".
func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
