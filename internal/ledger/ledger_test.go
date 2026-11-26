package ledger

import (
	"testing"
	"time"
)

func TestParseNPR(t *testing.T) {
	ok := map[string]Paisa{
		"120":      12000,
		"120.5":    12050,
		"120.50":   12050,
		"0.01":     1,
		"Rs 1,250": 125000,
		" 99.99 ":  9999,
		"1000000":  MaxAmount,
	}
	for in, want := range ok {
		got, err := ParseNPR(in)
		if err != nil || got != want {
			t.Errorf("ParseNPR(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	bad := []string{"", "0", "0.00", "-5", "+5", "1.234", "1.", ".5", "abc", "1e3", "1000000.01", "99999999999999999999"}
	for _, in := range bad {
		if _, err := ParseNPR(in); err == nil {
			t.Errorf("ParseNPR(%q) should fail", in)
		}
	}
}

func TestPaisaString(t *testing.T) {
	cases := map[Paisa]string{0: "Rs 0.00", 5: "Rs 0.05", 12050: "Rs 120.50", 123456789: "Rs 1,234,567.89", -250: "-Rs 2.50"}
	for in, want := range cases {
		if got := in.String(); got != want {
			t.Errorf("%d.String() = %q; want %q", in, got, want)
		}
	}
}

func TestSplitEqualAlwaysSumsToTotal(t *testing.T) {
	ids := []string{"a", "b", "c", "d", "e", "f", "g"}
	for n := 1; n <= len(ids); n++ {
		for total := Paisa(1); total <= 1000; total++ {
			shares, err := SplitEqual(total, ids[:n])
			if err != nil {
				t.Fatal(err)
			}
			var sum, lo, hi Paisa
			lo = total
			for _, s := range shares {
				sum += s
				lo, hi = min(lo, s), max(hi, s)
			}
			if sum != total {
				t.Fatalf("split %d among %d: sum %d", total, n, sum)
			}
			if hi-lo > 1 {
				t.Fatalf("split %d among %d: uneven %d..%d", total, n, lo, hi)
			}
		}
	}
}

func TestSplitEqualRemainderGoesToFirstMembers(t *testing.T) {
	shares, _ := SplitEqual(100, []string{"a", "b", "c"})
	if shares["a"] != 34 || shares["b"] != 33 || shares["c"] != 33 {
		t.Fatalf("got %v", shares)
	}
}

func TestSplitEqualErrors(t *testing.T) {
	if _, err := SplitEqual(100, nil); err != ErrNoMembers {
		t.Errorf("want ErrNoMembers, got %v", err)
	}
	if _, err := SplitEqual(0, []string{"a"}); err != ErrInvalidAmount {
		t.Errorf("want ErrInvalidAmount, got %v", err)
	}
}

func TestBalancesSumToZero(t *testing.T) {
	members := []Member{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	var expenses []Expense
	for i, amt := range []Paisa{1000, 333, 7, 25050} {
		shares, _ := SplitEqual(amt, []string{"a", "b", "c"})
		expenses = append(expenses, Expense{PaidBy: members[i%3].ID, Amount: amt, Shares: shares, CreatedAt: time.Now()})
	}
	var sum Paisa
	for _, v := range Balances(members, expenses) {
		sum += v
	}
	if sum != 0 {
		t.Fatalf("balances sum to %d", sum)
	}
}

func TestBalancesSimple(t *testing.T) {
	members := []Member{{ID: "a", Name: "Asha"}, {ID: "b", Name: "Bikash"}}
	shares, _ := SplitEqual(1000, []string{"a", "b"})
	bal := Balances(members, []Expense{{PaidBy: "a", Amount: 1000, Shares: shares}})
	if bal["a"] != 500 || bal["b"] != -500 {
		t.Fatalf("got %v", bal)
	}
}
