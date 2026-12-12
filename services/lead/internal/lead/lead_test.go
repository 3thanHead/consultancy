package lead_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/3thanHead/consultancy/services/lead/internal/lead"
	"github.com/3thanHead/consultancy/services/lead/internal/lead/leadtest"
)

func TestMemoryStore(t *testing.T) {
	leadtest.TestStore(t, func(*testing.T) lead.Store { return lead.NewMemoryStore() })
}

func TestClean(t *testing.T) {
	in := lead.New{
		Source:  lead.SourceContactUs,
		Company: &lead.NewCompany{Name: " Acme ", Domain: " Shop.Acme.Example "},
		Contact: &lead.NewContact{Name: " Ana ", Email: " Ana@Acme.Example ", Phone: " 555 "},
		Notes:   " hi ",
	}
	got, err := in.Clean()
	if err != nil {
		t.Fatal(err)
	}
	if *got.Company != (lead.NewCompany{Name: "Acme", Domain: "shop.acme.example"}) ||
		*got.Contact != (lead.NewContact{Name: "Ana", Email: "ana@acme.example", Phone: "555"}) || got.Notes != "hi" {
		t.Errorf("Clean = %+v %+v %q", *got.Company, *got.Contact, got.Notes)
	}
	if in.Company.Name != " Acme " {
		t.Error("Clean changed its input")
	}
}

func TestCleanRejects(t *testing.T) {
	ana := &lead.NewContact{Name: "Ana"}
	for want, n := range map[string]lead.New{
		"source must be":                      {Source: "billboard", Contact: ana},
		"a company or a contact is required":  {Source: lead.SourceManual},
		"company.name is required":            {Source: lead.SourceManual, Company: &lead.NewCompany{Name: " ", Domain: "a.example"}},
		"company.domain must be":              {Source: lead.SourceManual, Company: &lead.NewCompany{Name: "A", Domain: "https://a.example/secret"}},
		"contact.name is required":            {Source: lead.SourceManual, Contact: &lead.NewContact{Email: "a@a.example"}},
		"contact.email must be":               {Source: lead.SourceManual, Contact: &lead.NewContact{Name: "A", Email: "A <secret@a.example>"}},
		"contact.phone is longer than":        {Source: lead.SourceManual, Contact: &lead.NewContact{Name: "A", Phone: strings.Repeat("5", 201)}},
		"notes is longer than":                {Source: lead.SourceManual, Contact: ana, Notes: strings.Repeat("é", 10_001)},
		"notes has a character that isn't al": {Source: lead.SourceManual, Contact: ana, Notes: "a\x00b"},
	} {
		_, err := n.Clean()
		if !errors.Is(err, lead.ErrInvalid) || !strings.Contains(err.Error(), want) {
			t.Errorf("Clean = %v, want %q", err, want)
		} else if strings.Contains(err.Error(), "secret") {
			t.Errorf("the error repeats the value: %v", err)
		}
	}
}
