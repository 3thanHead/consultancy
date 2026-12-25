// Package intake turns the public site's intake form into a lead for the lead
// service.
package intake

import (
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Request is a project request from the public site's intake form. Anyone can
// send one, so it holds only what the form asks for.
type Request struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Company  string `json:"company"`
	Website  string `json:"website"`
	Phone    string `json:"phone"`
	Workflow string `json:"workflow"`
	// Trap is the form's honeypot: a field people never see, so only a bot
	// fills it in.
	Trap string `json:"nickname"`
}

// Lead is the lead a request becomes, in the lead service's POST /v1/leads
// shape (apps/lead/README.md).
type Lead struct {
	Source  string  `json:"source"`
	Company Company `json:"company"`
	Contact Contact `json:"contact"`
	Notes   string  `json:"notes"`
}

// Company is the lead's company.
type Company struct {
	Name   string `json:"name"`
	Domain string `json:"domain,omitempty"`
}

// Contact is the person who sent the request.
type Contact struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Phone string `json:"phone,omitempty"`
}

// SourceContactUs is the lead service's source for leads that come to us.
const SourceContactUs = "contact_us"

// FieldErrors says, for each field that is wrong, what to fix, in words the
// site can show next to the field.
type FieldErrors map[string]string

// The lead service's limit for its fields, and the form's own for the rest.
const (
	maxField    = 200
	maxPhone    = 40
	maxWorkflow = 5000
)

// The lead service's pattern for a company's domain.
var domainPattern = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]*[a-z0-9]$`)

// Caught reports whether the honeypot was filled in.
func (r Request) Caught() bool { return strings.TrimSpace(r.Trap) != "" }

// Lead returns the lead the request becomes, or what's wrong with each field.
// The site checks the same rules before sending (src/content/consultation.ts).
func (r Request) Lead() (Lead, FieldErrors) {
	errs := FieldErrors{}
	field := func(name string, v *string, max int, required, tooLong string) {
		*v = strings.TrimSpace(*v)
		switch {
		case *v == "" && required != "":
			errs[name] = required
		case utf8.RuneCountInString(*v) > max:
			errs[name] = tooLong
		case strings.ContainsRune(*v, 0):
			errs[name] = "Remove the character that isn't allowed."
		}
	}
	field("name", &r.Name, maxField, "Enter your name.", "Enter a name under 200 characters.")
	field("email", &r.Email, maxField, "Enter your email address.", "Enter an email address under 200 characters.")
	field("company", &r.Company, maxField, "Enter your company's name.", "Enter a company name under 200 characters.")
	field("website", &r.Website, maxField, "", "Enter a website under 200 characters.")
	field("phone", &r.Phone, maxPhone, "", "Enter a phone number under 40 characters.")
	field("workflow", &r.Workflow, maxWorkflow, "Tell us about the workflow.", "Keep this under 5,000 characters.")

	email := strings.ToLower(r.Email)
	if _, bad := errs["email"]; !bad && !validEmail(email) {
		errs["email"] = "Enter an email address such as name@company.com."
	}
	domain := ""
	if _, bad := errs["website"]; !bad && r.Website != "" {
		var ok bool
		if domain, ok = websiteDomain(r.Website); !ok {
			errs["website"] = "Enter a website such as company.com."
		}
	}
	if len(errs) > 0 {
		return Lead{}, errs
	}
	return Lead{
		Source:  SourceContactUs,
		Company: Company{Name: r.Company, Domain: domain},
		Contact: Contact{Name: r.Name, Email: email, Phone: r.Phone},
		Notes:   r.Workflow,
	}, nil
}

// validEmail is an address someone can reply to: a bare address, as the lead
// service takes it, on a domain with a dot.
func validEmail(s string) bool {
	a, err := mail.ParseAddress(s)
	at := strings.LastIndexByte(s, '@')
	return err == nil && a.Address == s && at > 0 && strings.Contains(s[at+1:], ".")
}

// websiteDomain turns what a visitor types as their website ("acme.com",
// "https://www.acme.com/about") into the domain a company is known by.
func websiteDomain(s string) (string, bool) {
	s = strings.ToLower(s)
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return "", false
	}
	host := strings.TrimPrefix(u.Hostname(), "www.")
	return host, domainPattern.MatchString(host)
}
