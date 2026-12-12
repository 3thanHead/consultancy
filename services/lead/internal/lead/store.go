package lead

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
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
	// List returns up to limit leads, newest first.
	List(ctx context.Context, limit int) ([]Lead, error)
}

// MemoryStore is a Store that loses its leads when the service stops.
type MemoryStore struct {
	mu        sync.RWMutex
	leads     []memoryLead // oldest first
	companies map[string]*Company
	contacts  map[string]*Contact
}

// memoryLead points at the shared company and contact, as a row would.
type memoryLead struct {
	lead    Lead // without Company and Contact
	company *Company
	contact *Contact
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
	l := memoryLead{lead: Lead{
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
	for _, l := range m.leads {
		if l.lead.ID == id {
			return l.copy(), nil
		}
	}
	return Lead{}, ErrNotFound
}

// List implements Store.
func (m *MemoryStore) List(_ context.Context, limit int) ([]Lead, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := []Lead{}
	for i := len(m.leads) - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, m.leads[i].copy())
	}
	return out, nil
}

func (l memoryLead) copy() Lead {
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
