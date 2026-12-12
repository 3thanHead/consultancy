package postgres

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/3thanHead/consultancy/pkg/config"
	"github.com/3thanHead/consultancy/services/workflows/internal/migrate"
	"github.com/3thanHead/consultancy/services/workflows/internal/pgtest"
	"github.com/3thanHead/consultancy/services/workflows/internal/workflow"
)

func TestOpenNeedsAURL(t *testing.T) {
	if _, err := Open(context.Background(), config.NewSecret("")); err == nil {
		t.Fatal("Open with no URL succeeded")
	}
}

func TestOpenDoesNotLeakTheURL(t *testing.T) {
	for _, url := range []string{
		"postgres://app:hunter2@host:notaport/db",
		"postgres://app:hunter2@127.0.0.1:1/db?sslmode=disable&connect_timeout=1",
	} {
		_, err := Open(context.Background(), config.NewSecret(url))
		if err == nil {
			t.Fatalf("Open(%q) succeeded", url)
		}
		if strings.Contains(err.Error(), "hunter2") {
			t.Errorf("error shows the password: %v", err)
		}
	}
}

// testDB connects to a new, empty database (see pgtest). It skips the test
// when TEST_DATABASE_URL is unset.
func testDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	db, err := Open(context.Background(), pgtest.NewDatabase(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	return db
}

// testStore returns a store on a new, migrated database.
func testStore(t *testing.T) *Store {
	t.Helper()
	ctx := context.Background()
	db := testDB(t)
	if err := Migrate(ctx, db, []string{"up"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	s, err := New(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestNewRefusesAnUnmigratedDatabase(t *testing.T) {
	_, err := New(context.Background(), testDB(t))
	if !errors.Is(err, migrate.ErrPending) || !strings.Contains(err.Error(), "make migrate-workflows") {
		t.Fatalf("New on an empty database = %v, want ErrPending telling you to migrate", err)
	}
}

// Every migration rolls back cleanly, and applies again after.
func TestMigrationsRollBack(t *testing.T) {
	ctx := context.Background()
	db := testDB(t)
	if err := Migrate(ctx, db, []string{"up"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	for {
		var out strings.Builder
		if err := Migrate(ctx, db, []string{"down"}, &out); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "no migrations to roll back") {
			break
		}
	}
	var tables int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM pg_tables
		WHERE schemaname = $1 AND tablename <> 'goose_db_version'`, Schema).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if tables != 0 {
		t.Errorf("%d tables left in %s after rolling every migration back", tables, Schema)
	}
	if err := Migrate(ctx, db, []string{"up"}, io.Discard); err != nil {
		t.Fatalf("migrating up again after rolling back: %v", err)
	}
	if _, err := New(ctx, db); err != nil {
		t.Fatal(err)
	}
}

func newID(t *testing.T) string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return "test-" + hex.EncodeToString(b)
}

func TestSaveAndGet(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	at := time.Date(2026, 11, 28, 9, 0, 0, 123456000, time.UTC)

	r := &workflow.Run{
		ID: newID(t), Workflow: "client-intake", Status: workflow.Pending, Actor: "unauthenticated",
		Inputs:    map[string]string{"email": "ada@example.com", "quote": `it's "fine"; DROP TABLE workflow_runs`},
		Steps:     []workflow.StepRun{{ID: "email", Uses: "text/email", Status: workflow.Pending}},
		History:   []workflow.Transition{{To: workflow.Pending, Actor: "unauthenticated", Reason: "created", At: at}},
		CreatedAt: at, UpdatedAt: at,
	}
	if err := s.Save(ctx, r); err != nil {
		t.Fatal(err)
	}

	// Move it on and save again: the run is replaced, and only the new
	// transitions are added.
	later := at.Add(time.Second)
	r.Status, r.UpdatedAt = workflow.Succeeded, later
	r.Steps[0].Status = workflow.Succeeded
	r.Steps[0].Outputs = map[string]string{"value": "ada@example.com"}
	r.Outputs = map[string]string{"email": "ada@example.com"}
	r.History = append(r.History,
		workflow.Transition{From: workflow.Pending, To: workflow.Running, Actor: "unauthenticated", Reason: "started", At: later},
		workflow.Transition{Step: "email", From: workflow.Pending, To: workflow.Succeeded, Actor: workflow.System, Reason: "finished", At: later},
		workflow.Transition{From: workflow.Running, To: workflow.Succeeded, Actor: workflow.System, Reason: "all steps succeeded", At: later},
	)
	if err := s.Save(ctx, r); err != nil {
		t.Fatal(err)
	}

	got, err := s.Get(ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != workflow.Succeeded || got.Workflow != "client-intake" || got.Actor != "unauthenticated" {
		t.Errorf("got %s %s by %s", got.Workflow, got.Status, got.Actor)
	}
	if got.Inputs["quote"] != r.Inputs["quote"] || got.Outputs["email"] != "ada@example.com" {
		t.Errorf("inputs %v, outputs %v", got.Inputs, got.Outputs)
	}
	if len(got.Steps) != 1 || got.Steps[0].Status != workflow.Succeeded || got.Steps[0].Outputs["value"] != "ada@example.com" {
		t.Errorf("steps %+v", got.Steps)
	}
	if !got.CreatedAt.Equal(at) || !got.UpdatedAt.Equal(later) {
		t.Errorf("created %v, updated %v", got.CreatedAt, got.UpdatedAt)
	}
	if len(got.History) != len(r.History) {
		t.Fatalf("got %d transitions, want %d", len(got.History), len(r.History))
	}
	for i, want := range r.History {
		h := got.History[i]
		if h.Step != want.Step || h.From != want.From || h.To != want.To || h.Actor != want.Actor || h.Reason != want.Reason || !h.At.Equal(want.At) {
			t.Errorf("transition %d = %+v, want %+v", i, h, want)
		}
	}
}

func TestPendingRunHasNoOutputs(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	at := time.Now().UTC().Truncate(time.Microsecond)
	r := &workflow.Run{
		ID: newID(t), Workflow: "w", Status: workflow.Pending, Actor: "a",
		Inputs: map[string]string{}, Steps: []workflow.StepRun{},
		History:   []workflow.Transition{{To: workflow.Pending, Actor: "a", Reason: "created", At: at}},
		CreatedAt: at, UpdatedAt: at,
	}
	if err := s.Save(ctx, r); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Outputs != nil {
		t.Errorf("outputs = %v, want nil", got.Outputs)
	}
}

func TestSaveRejectsLostHistory(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	at := time.Now().UTC()
	r := &workflow.Run{
		ID: newID(t), Workflow: "w", Status: workflow.Running, Actor: "a",
		Inputs: map[string]string{}, Steps: []workflow.StepRun{},
		History: []workflow.Transition{
			{To: workflow.Pending, Actor: "a", Reason: "created", At: at},
			{From: workflow.Pending, To: workflow.Running, Actor: "a", Reason: "started", At: at},
		},
		CreatedAt: at, UpdatedAt: at,
	}
	if err := s.Save(ctx, r); err != nil {
		t.Fatal(err)
	}
	r.History = r.History[:1]
	if err := s.Save(ctx, r); err == nil {
		t.Error("Save with fewer transitions than stored succeeded")
	}
}

func TestGetUnknownRun(t *testing.T) {
	s := testStore(t)
	if _, err := s.Get(context.Background(), newID(t)); !errors.Is(err, workflow.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}
