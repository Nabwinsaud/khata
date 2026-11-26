// Package store keeps groups and expenses in memory. Safe for concurrent use.
// Swap for a database later; handlers only depend on these methods.
package store

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/Nabwinsaud/khata/internal/ledger"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrInvalidGroup  = errors.New("a group needs a name and at least two members")
	ErrUnknownPayer  = errors.New("payer is not a member of this group")
	ErrDuplicateName = errors.New("member names must be unique within a group")
	ErrDescription   = errors.New("description is required (max 120 characters)")
)

type Store struct {
	mu       sync.RWMutex
	groups   map[string]ledger.Group
	order    []string
	expenses map[string][]ledger.Expense
	now      func() time.Time
}

func New() *Store {
	return &Store{groups: map[string]ledger.Group{}, expenses: map[string][]ledger.Expense{}, now: time.Now}
}

func newID() string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// CreateGroup makes a group with the given member names (trimmed, unique, at least two).
func (s *Store) CreateGroup(name string, memberNames []string) (ledger.Group, error) {
	name = strings.TrimSpace(name)
	seen := map[string]bool{}
	var members []ledger.Member
	for _, n := range memberNames {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		key := strings.ToLower(n)
		if seen[key] {
			return ledger.Group{}, ErrDuplicateName
		}
		seen[key] = true
		members = append(members, ledger.Member{ID: newID(), Name: n})
	}
	if name == "" || len(members) < 2 {
		return ledger.Group{}, ErrInvalidGroup
	}
	g := ledger.Group{ID: newID(), Name: name, Members: members, CreatedAt: s.now()}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.groups[g.ID] = g
	s.order = append(s.order, g.ID)
	return g, nil
}

// Group returns one group by id.
func (s *Store) Group(id string) (ledger.Group, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	g, ok := s.groups[id]
	if !ok {
		return ledger.Group{}, ErrNotFound
	}
	return g, nil
}

// Groups returns all groups, oldest first.
func (s *Store) Groups() []ledger.Group {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ledger.Group, 0, len(s.order))
	for _, id := range s.order {
		out = append(out, s.groups[id])
	}
	return out
}

// AddExpense records a payment split equally between every member of the group.
func (s *Store) AddExpense(groupID, paidBy, description string, amount ledger.Paisa) (ledger.Expense, error) {
	description = strings.TrimSpace(description)
	if description == "" || len(description) > 120 {
		return ledger.Expense{}, ErrDescription
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.groups[groupID]
	if !ok {
		return ledger.Expense{}, ErrNotFound
	}
	if !g.HasMember(paidBy) {
		return ledger.Expense{}, ErrUnknownPayer
	}
	shares, err := ledger.SplitEqual(amount, g.MemberIDs())
	if err != nil {
		return ledger.Expense{}, err
	}
	e := ledger.Expense{ID: newID(), GroupID: groupID, PaidBy: paidBy, Description: description,
		Amount: amount, Shares: shares, CreatedAt: s.now()}
	s.expenses[groupID] = append(s.expenses[groupID], e)
	return e, nil
}

// Expenses returns a copy of a group's expenses, newest first.
func (s *Store) Expenses(groupID string) ([]ledger.Expense, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, ok := s.groups[groupID]; !ok {
		return nil, ErrNotFound
	}
	out := append([]ledger.Expense(nil), s.expenses[groupID]...)
	ledger.SortNewestFirst(out)
	return out, nil
}
