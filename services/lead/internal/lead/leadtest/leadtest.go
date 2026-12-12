// Package leadtest checks that a lead.Store behaves as the interface says, so
// the memory and Postgres stores can't drift apart.
package leadtest

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/3thanHead/consultancy/services/lead/internal/lead"
)

// TestStore runs the checks, each on an empty store from newStore.
func TestStore(t *testing.T, newStore func(t *testing.T) lead.Store) {
	ctx := context.Background()
	create := func(t *testing.T, s lead.Store, n lead.New) lead.Lead {
		t.Helper()
		n, err := n.Clean()
		if err != nil {
			t.Fatal(err)
		}
		l, err := s.Create(ctx, n)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}

	t.Run("create and get, for every source", func(t *testing.T) {
		s := newStore(t)
		for _, source := range lead.Sources {
			l := create(t, s, lead.New{
				Source:  source,
				Company: &lead.NewCompany{Name: "Acme", Domain: "acme.example"},
				Contact: &lead.NewContact{Name: "Ana", Email: "ana@acme.example", Phone: "555"},
				Notes:   "Wants a dashboard",
			})
			if l.ID == "" || l.Source != source || l.Stage != lead.StageNew || l.Notes != "Wants a dashboard" ||
				l.Company == nil || l.Company.Name != "Acme" || l.Company.Domain != "acme.example" ||
				l.Contact == nil || l.Contact.Name != "Ana" || l.Contact.Email != "ana@acme.example" || l.Contact.Phone != "555" {
				t.Errorf("created %+v", l)
			}
			if time.Since(l.CreatedAt).Abs() > time.Minute || !l.UpdatedAt.Equal(l.CreatedAt) {
				t.Errorf("created at %v, updated at %v", l.CreatedAt, l.UpdatedAt)
			}
			got, err := s.Get(ctx, l.ID)
			if err != nil || !reflect.DeepEqual(got, l) {
				t.Errorf("Get = %+v, %v; want %+v", got, err, l)
			}
		}
	})

	t.Run("company or contact alone", func(t *testing.T) {
		s := newStore(t)
		if l := create(t, s, lead.New{Source: lead.SourceResearchAgent, Company: &lead.NewCompany{Name: "Acme"}}); l.Contact != nil || l.Company == nil {
			t.Errorf("company only: %+v", l)
		}
		if l := create(t, s, lead.New{Source: lead.SourceManual, Contact: &lead.NewContact{Name: "Ana"}}); l.Company != nil || l.Contact == nil {
			t.Errorf("contact only: %+v", l)
		}
	})

	t.Run("known company and contact are reused, not overwritten", func(t *testing.T) {
		s := newStore(t)
		a := create(t, s, lead.New{Source: lead.SourceManual,
			Company: &lead.NewCompany{Name: "Acme", Domain: "acme.example"},
			Contact: &lead.NewContact{Name: "Ana", Email: "ana@acme.example"}})
		b := create(t, s, lead.New{Source: lead.SourceContactUs,
			Company: &lead.NewCompany{Name: "Not Acme", Domain: "ACME.example"},
			Contact: &lead.NewContact{Name: "Not Ana", Email: "Ana@Acme.example", Phone: "555"}})
		if a.ID == b.ID {
			t.Error("the second lead replaced the first")
		}
		if b.Company.ID != a.Company.ID || b.Company.Name != "Acme" {
			t.Errorf("company = %+v, want the first lead's", b.Company)
		}
		if b.Contact.ID != a.Contact.ID || b.Contact.Name != "Ana" || b.Contact.Phone != "555" {
			t.Errorf("contact = %+v, want the first lead's with the phone filled in", b.Contact)
		}
		c := create(t, s, lead.New{Source: lead.SourceContactUs,
			Contact: &lead.NewContact{Name: "Ana", Email: "ana@acme.example", Phone: "666"}})
		if c.Contact.Phone != "555" {
			t.Errorf("phone = %q, want the stored 555", c.Contact.Phone)
		}
	})

	t.Run("without a domain or email, nothing is shared", func(t *testing.T) {
		s := newStore(t)
		n := lead.New{Source: lead.SourceManual, Company: &lead.NewCompany{Name: "Acme"}, Contact: &lead.NewContact{Name: "Ana"}}
		a, b := create(t, s, n), create(t, s, n)
		if a.Company.ID == b.Company.ID || a.Contact.ID == b.Contact.ID {
			t.Error("two leads share a company or contact that nothing identifies")
		}
	})

	t.Run("list is newest first, up to the limit", func(t *testing.T) {
		s := newStore(t)
		if got, err := s.List(ctx, lead.Filter{Limit: 10}); err != nil || got == nil || len(got) != 0 {
			t.Errorf("empty list = %#v, %v; want an empty slice", got, err)
		}
		var ids []string
		for range 3 {
			ids = append(ids, create(t, s, lead.New{Source: lead.SourceManual, Contact: &lead.NewContact{Name: "Ana"}}).ID)
		}
		got, err := s.List(ctx, lead.Filter{Limit: 2})
		if err != nil || len(got) != 2 || got[0].ID != ids[2] || got[1].ID != ids[1] {
			t.Errorf("List(2) = %+v, %v; want the last two, newest first", got, err)
		}
	})

	t.Run("moving through the stages", func(t *testing.T) {
		s := newStore(t)
		l := create(t, s, lead.New{Source: lead.SourceManual, Contact: &lead.NewContact{Name: "Ana"}})
		path := []lead.Stage{lead.StageContacted, lead.StageQualified, lead.StageDiscovery, lead.StageProposal, lead.StageAgreement, lead.StageWon}
		for _, to := range path {
			got, err := s.Move(ctx, l.ID, lead.Move{To: to, Reason: "because", Actor: "ops"})
			if err != nil || got.Stage != to || got.UpdatedAt.Before(l.UpdatedAt) {
				t.Fatalf("Move(%s) = %+v, %v", to, got, err)
			}
			if again, err := s.Move(ctx, l.ID, lead.Move{To: to, Actor: "ops"}); err != nil || !reflect.DeepEqual(again, got) {
				t.Errorf("Move(%s) again = %+v, %v; want no change", to, again, err)
			}
		}
		history, err := s.History(ctx, l.ID)
		if err != nil || len(history) != len(path) {
			t.Fatalf("History = %+v, %v; want %d moves", history, err, len(path))
		}
		from := "new"
		for i, c := range history {
			if c.Field != lead.FieldStage || c.From != from || c.To != string(path[i]) || c.Reason != "because" || c.Actor != "ops" || c.ChangedAt.IsZero() {
				t.Errorf("move %d = %+v", i, c)
			}
			from = c.To
		}
	})

	t.Run("a move that isn't allowed changes nothing", func(t *testing.T) {
		s := newStore(t)
		l := create(t, s, lead.New{Source: lead.SourceManual, Contact: &lead.NewContact{Name: "Ana"}})
		if _, err := s.Move(ctx, l.ID, lead.Move{To: lead.StageProposal, Actor: "ops"}); !errors.Is(err, lead.ErrStage) {
			t.Errorf("new to proposal = %v, want ErrStage", err)
		}
		got, _ := s.Get(ctx, l.ID)
		history, err := s.History(ctx, l.ID)
		if !reflect.DeepEqual(got, l) || err != nil || history == nil || len(history) != 0 {
			t.Errorf("after a refused move: %+v, history %#v, %v", got, history, err)
		}
	})

	t.Run("assigning", func(t *testing.T) {
		s := newStore(t)
		l := create(t, s, lead.New{Source: lead.SourceManual, Contact: &lead.NewContact{Name: "Ana"}})
		if owners, err := s.Owners(ctx); l.Owner != "" || err != nil || owners == nil || len(owners) != 0 {
			t.Errorf("new lead's owner = %q; owners = %#v, %v", l.Owner, owners, err)
		}
		other := create(t, s, lead.New{Source: lead.SourceManual, Contact: &lead.NewContact{Name: "Bo"}})
		if _, err := s.Assign(ctx, other.ID, lead.Assignment{Owner: "al@example.com", Actor: "boss"}); err != nil {
			t.Fatal(err)
		}
		for _, owner := range []string{"kim@example.com", "kim@example.com", "", "kim@example.com"} {
			if got, err := s.Assign(ctx, l.ID, lead.Assignment{Owner: owner, Actor: "boss"}); err != nil || got.Owner != owner || got.Stage != lead.StageNew {
				t.Fatalf("Assign(%q) = %+v, %v", owner, got, err)
			}
		}
		if owners, err := s.Owners(ctx); err != nil || !reflect.DeepEqual(owners, []string{"al@example.com", "kim@example.com"}) {
			t.Errorf("owners = %v, %v", owners, err)
		}
		history, err := s.History(ctx, l.ID)
		if err != nil || len(history) != 3 {
			t.Fatalf("History = %+v, %v; want 3 changes", history, err)
		}
		if c := history[1]; c.Field != lead.FieldOwner || c.From != "kim@example.com" || c.To != "" || c.Actor != "boss" || c.ChangedAt.IsZero() {
			t.Errorf("unassigning recorded %+v", c)
		}
	})

	t.Run("filters", func(t *testing.T) {
		s := newStore(t)
		a := create(t, s, lead.New{Source: lead.SourceContactUs,
			Company: &lead.NewCompany{Name: "100% Acme", Domain: "acme.example"}, Contact: &lead.NewContact{Name: "Ana", Email: "ana@mail.example"}})
		b := create(t, s, lead.New{Source: lead.SourceManual, Contact: &lead.NewContact{Name: "Bo"}})
		c := create(t, s, lead.New{Source: lead.SourceManual, Company: &lead.NewCompany{Name: "Cobalt"}})
		if _, err := s.Assign(ctx, a.ID, lead.Assignment{Owner: "kim@example.com", Actor: "boss"}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Move(ctx, b.ID, lead.Move{To: lead.StageContacted, Actor: "boss"}); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			f    lead.Filter
			want []string
		}{
			{lead.Filter{}, []string{c.ID, b.ID, a.ID}},
			{lead.Filter{Source: lead.SourceManual}, []string{c.ID, b.ID}},
			{lead.Filter{Stage: lead.StageContacted}, []string{b.ID}},
			{lead.Filter{Owner: "KIM@example.com"}, []string{a.ID}},
			{lead.Filter{Unassigned: true}, []string{c.ID, b.ID}},
			{lead.Filter{Unassigned: true, Stage: lead.StageNew}, []string{c.ID}},
			{lead.Filter{Search: " ACME "}, []string{a.ID}},
			{lead.Filter{Search: "mail.ex"}, []string{a.ID}},
			{lead.Filter{Search: "bo"}, []string{b.ID}},
			{lead.Filter{Search: "cob"}, []string{c.ID}},
			{lead.Filter{Search: "0%"}, []string{a.ID}},
			{lead.Filter{Search: "%"}, []string{a.ID}},
			{lead.Filter{Search: "_"}, nil},
		} {
			tc.f.Limit = 10
			f, err := tc.f.Clean()
			if err != nil {
				t.Fatal(err)
			}
			leads, err := s.List(ctx, f)
			var got []string
			for _, l := range leads {
				got = append(got, l.ID)
			}
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("List(%+v) = %v, %v; want %v", f, got, err, tc.want)
			}
		}
	})

	t.Run("two moves at once: one wins", func(t *testing.T) {
		s := newStore(t)
		l := create(t, s, lead.New{Source: lead.SourceManual, Contact: &lead.NewContact{Name: "Ana"}})
		errs := make(chan error, 2)
		for _, to := range []lead.Stage{lead.StageDeclined, lead.StageClosed} {
			go func() {
				_, err := s.Move(ctx, l.ID, lead.Move{To: to, Reason: "because", Actor: "ops"})
				errs <- err
			}()
		}
		a, b := <-errs, <-errs
		if (a == nil) == (b == nil) || !errors.Is(errors.Join(a, b), lead.ErrStage) {
			t.Errorf("errors = %v, %v; want one ErrStage", a, b)
		}
		if history, _ := s.History(ctx, l.ID); len(history) != 1 {
			t.Errorf("history = %+v, want one move", history)
		}
	})

	t.Run("unknown leads", func(t *testing.T) {
		s := newStore(t)
		for _, id := range []string{"00000000-0000-4000-8000-000000000000", "nope", ""} {
			if _, err := s.Get(ctx, id); !errors.Is(err, lead.ErrNotFound) {
				t.Errorf("Get(%q) = %v, want ErrNotFound", id, err)
			}
			if _, err := s.Move(ctx, id, lead.Move{To: lead.StageContacted, Actor: "ops"}); !errors.Is(err, lead.ErrNotFound) {
				t.Errorf("Move(%q) = %v, want ErrNotFound", id, err)
			}
			if _, err := s.Assign(ctx, id, lead.Assignment{Actor: "ops"}); !errors.Is(err, lead.ErrNotFound) {
				t.Errorf("Assign(%q) = %v, want ErrNotFound", id, err)
			}
			if _, err := s.History(ctx, id); !errors.Is(err, lead.ErrNotFound) {
				t.Errorf("History(%q) = %v, want ErrNotFound", id, err)
			}
		}
	})
}
