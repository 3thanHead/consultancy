package lead

import (
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Field is a part of a lead whose changes are recorded.
type Field string

// The recorded fields. The database allows the same ones.
const (
	FieldStage Field = "stage"
	FieldOwner Field = "owner"
)

// Change is one recorded change to a lead.
type Change struct {
	Field     Field     `json:"field"`
	From      string    `json:"from"`
	To        string    `json:"to"`
	Reason    string    `json:"reason"`
	Actor     string    `json:"actor"`
	ChangedAt time.Time `json:"changed_at"`
}

// Assignment is a request to give a lead to a staff member.
type Assignment struct {
	Owner string // their email, or "" for nobody
	Actor string // who asked
}

// Clean returns a with its owner trimmed and in lower case, or ErrInvalid.
func (a Assignment) Clean() (Assignment, error) {
	a.Owner = strings.ToLower(strings.TrimSpace(a.Owner))
	if a.Owner != "" && !validEmail(a.Owner) {
		return Assignment{}, fmt.Errorf("%w: owner must be an email address, or empty for nobody", ErrInvalid)
	}
	return a, nil
}

// Filter picks leads. Its zero values match every lead.
type Filter struct {
	Source     Source
	Stage      Stage
	Owner      string // an email
	Unassigned bool   // only leads without an owner
	Search     string // in the company's name or domain, or the contact's name or email
	Limit      int
}

// Clean returns f with its text trimmed and in lower case, or ErrInvalid.
func (f Filter) Clean() (Filter, error) {
	if f.Source != "" && !slices.Contains(Sources, f.Source) {
		return Filter{}, fmt.Errorf("%w: source must be one of %v", ErrInvalid, Sources)
	}
	if _, ok := moves[f.Stage]; f.Stage != "" && !ok {
		return Filter{}, fmt.Errorf("%w: stage isn't one a lead can have", ErrInvalid)
	}
	f.Owner = strings.ToLower(strings.TrimSpace(f.Owner))
	f.Search = strings.ToLower(strings.TrimSpace(f.Search))
	for _, v := range []string{f.Owner, f.Search} {
		if utf8.RuneCountInString(v) > maxField || strings.ContainsRune(v, 0) || !utf8.ValidString(v) {
			return Filter{}, fmt.Errorf("%w: owner and search can be up to %d characters of text", ErrInvalid, maxField)
		}
	}
	return f, nil
}

func (f Filter) matches(l Lead) bool {
	if (f.Source != "" && l.Source != f.Source) || (f.Stage != "" && l.Stage != f.Stage) ||
		(f.Owner != "" && l.Owner != f.Owner) || (f.Unassigned && l.Owner != "") {
		return false
	}
	var in []string
	if l.Company != nil {
		in = append(in, l.Company.Name, l.Company.Domain)
	}
	if l.Contact != nil {
		in = append(in, l.Contact.Name, l.Contact.Email)
	}
	return f.Search == "" || slices.ContainsFunc(in, func(v string) bool {
		return strings.Contains(strings.ToLower(v), f.Search)
	})
}

func validEmail(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && a.Address == s && utf8.RuneCountInString(s) <= maxField && !strings.ContainsRune(s, 0)
}
