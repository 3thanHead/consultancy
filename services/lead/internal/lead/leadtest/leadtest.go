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
		if got, err := s.List(ctx, 10); err != nil || got == nil || len(got) != 0 {
			t.Errorf("empty list = %#v, %v; want an empty slice", got, err)
		}
		var ids []string
		for range 3 {
			ids = append(ids, create(t, s, lead.New{Source: lead.SourceManual, Contact: &lead.NewContact{Name: "Ana"}}).ID)
		}
		got, err := s.List(ctx, 2)
		if err != nil || len(got) != 2 || got[0].ID != ids[2] || got[1].ID != ids[1] {
			t.Errorf("List(2) = %+v, %v; want the last two, newest first", got, err)
		}
	})

	t.Run("unknown leads", func(t *testing.T) {
		s := newStore(t)
		for _, id := range []string{"00000000-0000-4000-8000-000000000000", "nope", ""} {
			if _, err := s.Get(ctx, id); !errors.Is(err, lead.ErrNotFound) {
				t.Errorf("Get(%q) = %v, want ErrNotFound", id, err)
			}
		}
	})
}
