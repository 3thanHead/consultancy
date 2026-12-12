package lead

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"
)

// ErrNotFound is returned for a lead that doesn't exist.
var ErrNotFound = errors.New("lead not found")

// Store keeps leads.
//
// Companies are shared by domain, and contacts by email: a new lead for a
// known one links to it. Its stored details stay as they are, so a public form
// can't overwrite them; only a missing phone number is filled in.
type Store interface {
	// Create adds a lead at StageNew. n must come from New.Clean.
	Create(ctx context.Context, n New) (Lead, error)
	// Get returns a lead, or ErrNotFound.
	Get(ctx context.Context, id string) (Lead, error)
	// List returns up to f.Limit leads that match f, newest first. f must come
	// from Filter.Clean.
	List(ctx context.Context, f Filter) ([]Lead, error)
	// Owners returns everyone who has a lead, in order.
	Owners(ctx context.Context) ([]string, error)
	// Move moves a lead to another stage, records the change and returns the
	// lead. It returns ErrNotFound, or ErrStage if the lead can't move there.
	// A lead that's there already stays as it is, with nothing recorded, so a
	// caller can safely try again. m must come from Move.Clean.
	Move(ctx context.Context, id string, m Move) (Lead, error)
	// Assign gives a lead to its new owner, records the change and returns the
	// lead, or ErrNotFound. If they have it already, nothing is recorded. a must
	// come from Assignment.Clean.
	Assign(ctx context.Context, id string, a Assignment) (Lead, error)
	// History returns every change to a lead, oldest first, or ErrNotFound.
	History(ctx context.Context, id string) ([]Change, error)
}

// MemoryStore is a Store that loses its leads when the service stops.
type MemoryStore struct {
	mu        sync.RWMutex
	leads     []*memoryLead // oldest first
	companies map[string]*Company
	contacts  map[string]*Contact
}

// memoryLead points at the shared company and contact, as a row would.
type memoryLead struct {
	lead    Lead // without Company and Contact
	company *Company
	contact *Contact
	history []Change
}

// NewMemoryStore returns an empty in-memory store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{companies: map[string]*Company{}, contacts: map[string]*Contact{}}
}

// Create implements Store.
func (m *MemoryStore) Create(_ context.Context, n New) (Lead, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	l := &memoryLead{lead: Lead{
		ID: newID(), Source: n.Source, Stage: StageNew, Notes: n.Notes, CreatedAt: now, UpdatedAt: now,
	}}
	if c := n.Company; c != nil {
		l.company = m.companies[c.Domain]
		if l.company == nil {
			l.company = &Company{ID: newID(), Name: c.Name, Domain: c.Domain}
			if c.Domain != "" {
				m.companies[c.Domain] = l.company
			}
		}
	}
	if c := n.Contact; c != nil {
		l.contact = m.contacts[c.Email]
		if l.contact == nil {
			l.contact = &Contact{ID: newID(), Name: c.Name, Email: c.Email, Phone: c.Phone}
			if c.Email != "" {
				m.contacts[c.Email] = l.contact
			}
		} else if l.contact.Phone == "" {
			l.contact.Phone = c.Phone
		}
	}
	m.leads = append(m.leads, l)
	return l.copy(), nil
}

// Get implements Store.
func (m *MemoryStore) Get(_ context.Context, id string) (Lead, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	l, err := m.find(id)
	if err != nil {
		return Lead{}, err
	}
	return l.copy(), nil
}

// find returns the stored lead. The caller holds the lock.
func (m *MemoryStore) find(id string) (*memoryLead, error) {
	for _, l := range m.leads {
		if l.lead.ID == id {
			return l, nil
		}
	}
	return nil, ErrNotFound
}

// Move implements Store.
func (m *MemoryStore) Move(_ context.Context, id string, mv Move) (Lead, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, err := m.find(id)
	if err != nil {
		return Lead{}, err
	}
	if l.lead.Stage == mv.To {
		return l.copy(), nil
	}
	if err := CheckMove(l.lead.Stage, mv.To); err != nil {
		return Lead{}, err
	}
	l.record(Change{Field: FieldStage, From: string(l.lead.Stage), To: string(mv.To), Reason: mv.Reason, Actor: mv.Actor})
	l.lead.Stage = mv.To
	return l.copy(), nil
}

// Assign implements Store.
func (m *MemoryStore) Assign(_ context.Context, id string, a Assignment) (Lead, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, err := m.find(id)
	if err != nil {
		return Lead{}, err
	}
	if l.lead.Owner != a.Owner {
		l.record(Change{Field: FieldOwner, From: l.lead.Owner, To: a.Owner, Actor: a.Actor})
		l.lead.Owner = a.Owner
	}
	return l.copy(), nil
}

func (l *memoryLead) record(c Change) {
	c.ChangedAt = time.Now().UTC()
	l.history = append(l.history, c)
	l.lead.UpdatedAt = c.ChangedAt
}

// History implements Store.
func (m *MemoryStore) History(_ context.Context, id string) ([]Change, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	l, err := m.find(id)
	if err != nil {
		return nil, err
	}
	return append([]Change{}, l.history...), nil
}

// List implements Store.
func (m *MemoryStore) List(_ context.Context, f Filter) ([]Lead, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := []Lead{}
	for i := len(m.leads) - 1; i >= 0 && len(out) < f.Limit; i-- {
		if l := m.leads[i].copy(); f.matches(l) {
			out = append(out, l)
		}
	}
	return out, nil
}

// Owners implements Store.
func (m *MemoryStore) Owners(context.Context) ([]string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := []string{}
	for _, l := range m.leads {
		if o := l.lead.Owner; o != "" && !slices.Contains(out, o) {
			out = append(out, o)
		}
	}
	slices.Sort(out)
	return out, nil
}

func (l *memoryLead) copy() Lead {
	out := l.lead
	if l.company != nil {
		c := *l.company
		out.Company = &c
	}
	if l.contact != nil {
		c := *l.contact
		out.Contact = &c
	}
	return out
}

// newID returns a random (version 4) UUID, like the database's.
func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // never fails
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
