// Package lead holds leads: possible clients, where each came from, and the
// company and person behind it.
package lead

import (
	"errors"
	"fmt"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Source is where a lead came from.
type Source string

// The sources a lead can have. The database allows the same ones.
const (
	SourceResearchAgent Source = "research_agent"
	SourceWebPlugin     Source = "web_plugin"
	SourceContactUs     Source = "contact_us"
	SourceManual        Source = "manual"
)

// Sources lists every source.
var Sources = []Source{SourceResearchAgent, SourceWebPlugin, SourceContactUs, SourceManual}

// StageNew is the stage every lead starts at. The other stages come with #92.
const StageNew = "new"

// Company is the organization behind a lead. Its domain identifies it.
type Company struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Domain string `json:"domain,omitempty"`
}

// Contact is the person behind a lead. Their email identifies them.
type Contact struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
	Phone string `json:"phone,omitempty"`
}

// Lead is a possible client. It has a company, a contact or both.
type Lead struct {
	ID        string    `json:"id"`
	Source    Source    `json:"source"`
	Stage     string    `json:"stage"`
	Company   *Company  `json:"company,omitempty"`
	Contact   *Contact  `json:"contact,omitempty"`
	Notes     string    `json:"notes"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// New is what's needed to add a lead.
type New struct {
	Source  Source      `json:"source"`
	Company *NewCompany `json:"company"`
	Contact *NewContact `json:"contact"`
	Notes   string      `json:"notes"`
}

// NewCompany is the company of a New lead.
type NewCompany struct {
	Name   string `json:"name"`
	Domain string `json:"domain"`
}

// NewContact is the contact of a New lead.
type NewContact struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Phone string `json:"phone"`
}

// ErrInvalid means a New lead is missing something or has a bad value. The
// error's text says what, without repeating the value.
var ErrInvalid = errors.New("invalid lead")

const (
	maxField = 200
	maxNotes = 10_000
)

var domainPattern = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]*[a-z0-9]$`)

// Clean returns n with its spaces trimmed and its domain and email in lower
// case, or ErrInvalid.
func (n New) Clean() (New, error) {
	invalid := func(format string, args ...any) (New, error) {
		return New{}, fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
	}
	if !slices.Contains(Sources, n.Source) {
		return invalid("source must be one of %v", Sources)
	}
	if n.Company == nil && n.Contact == nil {
		return invalid("a company or a contact is required")
	}

	type field struct {
		name  string
		value *string
		max   int
	}
	fields := []field{{"notes", &n.Notes, maxNotes}}
	if n.Company != nil {
		c := *n.Company // don't change the caller's
		n.Company = &c
		fields = append(fields, field{"company.name", &c.Name, maxField}, field{"company.domain", &c.Domain, maxField})
	}
	if n.Contact != nil {
		c := *n.Contact
		n.Contact = &c
		fields = append(fields, field{"contact.name", &c.Name, maxField},
			field{"contact.email", &c.Email, maxField}, field{"contact.phone", &c.Phone, maxField})
	}
	for _, f := range fields {
		*f.value = strings.TrimSpace(*f.value)
		if utf8.RuneCountInString(*f.value) > f.max {
			return invalid("%s is longer than %d characters", f.name, f.max)
		}
		// Postgres can't store a NUL in text.
		if strings.ContainsRune(*f.value, 0) {
			return invalid("%s has a character that isn't allowed", f.name)
		}
	}

	if c := n.Company; c != nil {
		c.Domain = strings.ToLower(c.Domain)
		if c.Name == "" {
			return invalid("company.name is required")
		}
		if c.Domain != "" && !domainPattern.MatchString(c.Domain) {
			return invalid("company.domain must be a domain such as example.com")
		}
	}
	if c := n.Contact; c != nil {
		c.Email = strings.ToLower(c.Email)
		if c.Name == "" {
			return invalid("contact.name is required")
		}
		if c.Email != "" {
			if a, err := mail.ParseAddress(c.Email); err != nil || a.Address != c.Email {
				return invalid("contact.email must be an email address")
			}
		}
	}
	return n, nil
}
