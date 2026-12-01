// Package ledger holds the money rules of khata. Everything here is pure: no I/O,
// no clocks, no randomness, so it can be tested exhaustively.
//
// Money is always an integer number of paisa (1 NPR = 100 paisa). Never float64.
package ledger

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Paisa is an amount of Nepali rupees in paisa. 12050 means Rs 120.50.
type Paisa int64

// MaxAmount caps a single expense at Rs 10,00,000 to catch typos.
const MaxAmount Paisa = 1_000_000_00

var (
	ErrInvalidAmount = errors.New("amount must be a positive number with at most 2 decimals")
	ErrTooLarge      = errors.New("amount is larger than Rs 10,00,000")
	ErrNoMembers     = errors.New("an expense needs at least one member to split between")
)

// ParseNPR turns user input like "120", "120.5" or "120.50" into paisa.
func ParseNPR(s string) (Paisa, error) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "Rs"))
	s = strings.ReplaceAll(s, ",", "")
	if s == "" || strings.HasPrefix(s, "-") || strings.HasPrefix(s, "+") {
		return 0, ErrInvalidAmount
	}
	whole, frac, hasDot := strings.Cut(s, ".")
	if whole == "" || (hasDot && (len(frac) == 0 || len(frac) > 2)) {
		return 0, ErrInvalidAmount
	}
	for len(frac) < 2 {
		frac += "0"
	}
	rupees, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, ErrInvalidAmount
	}
	paisa, err := strconv.ParseInt(frac, 10, 64)
	if err != nil {
		return 0, ErrInvalidAmount
	}
	if rupees > int64(MaxAmount/100) {
		return 0, ErrTooLarge
	}
	p := Paisa(rupees*100 + paisa)
	if p <= 0 {
		return 0, ErrInvalidAmount
	}
	if p > MaxAmount {
		return 0, ErrTooLarge
	}
	return p, nil
}

// String renders paisa as "Rs 1,234.50" (negative amounts get a leading minus).
func (p Paisa) String() string {
	sign := ""
	if p < 0 {
		sign = "-"
		p = -p
	}
	return fmt.Sprintf("%sRs %s.%02d", sign, groupThousands(int64(p/100)), int64(p%100))
}

// Decimal renders paisa as plain rupees for machine output, e.g. "1250.50": no "Rs",
// no grouping, always 2 decimals. Integer arithmetic only, so it round-trips through
// ParseNPR exactly.
func (p Paisa) Decimal() string {
	sign := ""
	if p < 0 {
		sign = "-"
		p = -p
	}
	return fmt.Sprintf("%s%d.%02d", sign, int64(p/100), int64(p%100))
}

func groupThousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// Member is a person inside one group.
type Member struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Group is a set of people sharing costs (a flat, a trip).
type Group struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Members   []Member  `json:"members"`
	CreatedAt time.Time `json:"created_at"`
}

// HasMember reports whether id belongs to this group.
func (g Group) HasMember(id string) bool {
	for _, m := range g.Members {
		if m.ID == id {
			return true
		}
	}
	return false
}

// MemberIDs returns member ids in group order.
func (g Group) MemberIDs() []string {
	ids := make([]string, len(g.Members))
	for i, m := range g.Members {
		ids[i] = m.ID
	}
	return ids
}

// Expense is one payment made by one member on behalf of others. Immutable once recorded.
type Expense struct {
	ID          string           `json:"id"`
	GroupID     string           `json:"group_id"`
	PaidBy      string           `json:"paid_by"`
	Description string           `json:"description"`
	Amount      Paisa            `json:"amount"`
	Shares      map[string]Paisa `json:"shares"`
	CreatedAt   time.Time        `json:"created_at"`
}

// SplitEqual divides total between members so the shares add up to exactly total.
// Leftover paisa go one each to the first members in the given order, so the result
// is deterministic.
func SplitEqual(total Paisa, memberIDs []string) (map[string]Paisa, error) {
	if len(memberIDs) == 0 {
		return nil, ErrNoMembers
	}
	if total <= 0 {
		return nil, ErrInvalidAmount
	}
	n := Paisa(len(memberIDs))
	base, rem := total/n, total%n
	shares := make(map[string]Paisa, len(memberIDs))
	for i, id := range memberIDs {
		shares[id] = base
		if Paisa(i) < rem {
			shares[id]++
		}
	}
	return shares, nil
}

// Balances returns each member's net position: positive means the group owes them,
// negative means they owe the group. The values always sum to zero.
func Balances(members []Member, expenses []Expense) map[string]Paisa {
	bal := make(map[string]Paisa, len(members))
	for _, m := range members {
		bal[m.ID] = 0
	}
	for _, e := range expenses {
		bal[e.PaidBy] += e.Amount
		for id, share := range e.Shares {
			bal[id] -= share
		}
	}
	return bal
}

// Total returns the sum of recorded expense amounts in the given slice; the caller
// scopes the slice to one group. It is 0 for an empty or nil slice. With amounts
// capped at MaxAmount, int64 would need ~9e10 expenses to overflow, so no guard.
func Total(expenses []Expense) Paisa {
	var sum Paisa
	for _, e := range expenses {
		sum += e.Amount
	}
	return sum
}

// Line is one row of a balance sheet, ready for display.
type Line struct {
	Member Member `json:"member"`
	Amount Paisa  `json:"amount"`
}

// Sheet returns balances in group member order.
func Sheet(g Group, expenses []Expense) []Line {
	bal := Balances(g.Members, expenses)
	out := make([]Line, 0, len(g.Members))
	for _, m := range g.Members {
		out = append(out, Line{Member: m, Amount: bal[m.ID]})
	}
	return out
}

// SortNewestFirst orders expenses by creation time, newest first.
func SortNewestFirst(es []Expense) {
	sort.SliceStable(es, func(i, j int) bool { return es[i].CreatedAt.After(es[j].CreatedAt) })
}
