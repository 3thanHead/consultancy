package intake_test

import (
	"strings"
	"testing"

	"github.com/3thanHead/consultancy/apps/intake/internal/intake"
)

func validRequest() intake.Request {
	return intake.Request{
		Name:     " Ana Silva ",
		Email:    " Ana@Acme.Example ",
		Company:  " Acme ",
		Website:  "https://www.Acme.Example/about",
		Phone:    " 555 0100 ",
		Workflow: " We copy vendor forms into the ERP by hand. ",
	}
}

func TestIntakeLead(t *testing.T) {
	n, errs := validRequest().Lead()
	if errs != nil {
		t.Fatalf("Lead: %v", errs)
	}
	if n.Source != intake.SourceContactUs {
		t.Errorf("source = %q, want contact_us", n.Source)
	}
	if n.Company != (intake.Company{Name: "Acme", Domain: "acme.example"}) {
		t.Errorf("company = %+v", n.Company)
	}
	if n.Contact != (intake.Contact{Name: "Ana Silva", Email: "ana@acme.example", Phone: "555 0100"}) {
		t.Errorf("contact = %+v", n.Contact)
	}
	if n.Notes != "We copy vendor forms into the ERP by hand." {
		t.Errorf("notes = %q", n.Notes)
	}
}

func TestIntakeOptionalFields(t *testing.T) {
	i := validRequest()
	i.Website, i.Phone = "  ", ""
	n, errs := i.Lead()
	if errs != nil {
		t.Fatalf("Lead: %v", errs)
	}
	if n.Company.Domain != "" || n.Contact.Phone != "" {
		t.Errorf("got domain %q phone %q, want both empty", n.Company.Domain, n.Contact.Phone)
	}
}

func TestIntakeWebsite(t *testing.T) {
	for in, want := range map[string]string{
		"acme.example":                   "acme.example",
		"WWW.Acme.Example":               "acme.example",
		"http://shop.acme.example:8080/": "shop.acme.example",
		"https://acme.example/a?b=c#d":   "acme.example",
	} {
		i := validRequest()
		i.Website = in
		n, errs := i.Lead()
		if errs != nil {
			t.Errorf("%q: %v", in, errs)
			continue
		}
		if n.Company.Domain != want {
			t.Errorf("%q: domain %q, want %q", in, n.Company.Domain, want)
		}
	}
}

func TestIntakeFieldErrors(t *testing.T) {
	long := strings.Repeat("a", 201)
	for name, tc := range map[string]struct {
		change func(*intake.Request)
		field  string
	}{
		"no name":           {func(i *intake.Request) { i.Name = " " }, "name"},
		"long name":         {func(i *intake.Request) { i.Name = long }, "name"},
		"no email":          {func(i *intake.Request) { i.Email = "" }, "email"},
		"not an email":      {func(i *intake.Request) { i.Email = "ana" }, "email"},
		"email, no dot":     {func(i *intake.Request) { i.Email = "ana@localhost" }, "email"},
		"email with a name": {func(i *intake.Request) { i.Email = "Ana <ana@acme.example>" }, "email"},
		"no company":        {func(i *intake.Request) { i.Company = "" }, "company"},
		"bad website":       {func(i *intake.Request) { i.Website = "not a site" }, "website"},
		"ftp website":       {func(i *intake.Request) { i.Website = "ftp://acme.example" }, "website"},
		"website with user": {func(i *intake.Request) { i.Website = "https://ana:pw@acme.example" }, "website"},
		"long phone":        {func(i *intake.Request) { i.Phone = strings.Repeat("5", 41) }, "phone"},
		"no workflow":       {func(i *intake.Request) { i.Workflow = "\n" }, "workflow"},
		"long workflow":     {func(i *intake.Request) { i.Workflow = strings.Repeat("a", 5001) }, "workflow"},
		"NUL in workflow":   {func(i *intake.Request) { i.Workflow = "a\x00b" }, "workflow"},
	} {
		i := validRequest()
		tc.change(&i)
		_, errs := i.Lead()
		if len(errs) != 1 || errs[tc.field] == "" {
			t.Errorf("%s: errors %v, want one for %s", name, errs, tc.field)
		}
	}
}

func TestIntakeReportsEveryField(t *testing.T) {
	_, errs := intake.Request{}.Lead()
	for _, f := range []string{"name", "email", "company", "workflow"} {
		if errs[f] == "" {
			t.Errorf("no error for empty %s: %v", f, errs)
		}
	}
	if len(errs) != 4 {
		t.Errorf("errors %v, want only the four required fields", errs)
	}
}

func TestIntakeCaught(t *testing.T) {
	i := validRequest()
	if i.Caught() {
		t.Error("an empty honeypot was caught")
	}
	i.Trap = "Bob"
	if !i.Caught() {
		t.Error("a filled honeypot wasn't caught")
	}
}
