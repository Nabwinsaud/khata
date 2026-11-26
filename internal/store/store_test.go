package store

import (
	"errors"
	"sync"
	"testing"
)

func TestCreateGroupValidation(t *testing.T) {
	s := New()
	if _, err := s.CreateGroup("Flat", []string{"Asha"}); !errors.Is(err, ErrInvalidGroup) {
		t.Errorf("one member: got %v", err)
	}
	if _, err := s.CreateGroup("  ", []string{"Asha", "Bikash"}); !errors.Is(err, ErrInvalidGroup) {
		t.Errorf("blank name: got %v", err)
	}
	if _, err := s.CreateGroup("Flat", []string{"Asha", "asha "}); !errors.Is(err, ErrDuplicateName) {
		t.Errorf("duplicate: got %v", err)
	}
	g, err := s.CreateGroup(" Flat ", []string{"Asha", "", " Bikash "})
	if err != nil || g.Name != "Flat" || len(g.Members) != 2 || g.Members[1].Name != "Bikash" {
		t.Fatalf("got %+v, %v", g, err)
	}
}

func TestAddExpense(t *testing.T) {
	s := New()
	g, _ := s.CreateGroup("Trip", []string{"Asha", "Bikash", "Chandra"})
	e, err := s.AddExpense(g.ID, g.Members[0].ID, "Bus to Pokhara", 100)
	if err != nil {
		t.Fatal(err)
	}
	var sum int64
	for _, v := range e.Shares {
		sum += int64(v)
	}
	if sum != 100 {
		t.Fatalf("shares sum %d", sum)
	}
	if _, err := s.AddExpense(g.ID, "stranger", "x", 100); !errors.Is(err, ErrUnknownPayer) {
		t.Errorf("unknown payer: got %v", err)
	}
	if _, err := s.AddExpense("nope", g.Members[0].ID, "x", 100); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown group: got %v", err)
	}
	if _, err := s.AddExpense(g.ID, g.Members[0].ID, " ", 100); !errors.Is(err, ErrDescription) {
		t.Errorf("blank description: got %v", err)
	}
}

func TestExpensesAreCopied(t *testing.T) {
	s := New()
	g, _ := s.CreateGroup("Trip", []string{"Asha", "Bikash"})
	_, _ = s.AddExpense(g.ID, g.Members[0].ID, "Tea", 100)
	es, _ := s.Expenses(g.ID)
	es[0].Amount = 1
	again, _ := s.Expenses(g.ID)
	if again[0].Amount != 100 {
		t.Fatal("caller mutated stored expense")
	}
}

func TestConcurrentAdds(t *testing.T) {
	s := New()
	g, _ := s.CreateGroup("Flat", []string{"Asha", "Bikash"})
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = s.AddExpense(g.ID, g.Members[0].ID, "Milk", 10)
		}()
	}
	wg.Wait()
	es, _ := s.Expenses(g.ID)
	if len(es) != 50 {
		t.Fatalf("got %d expenses", len(es))
	}
}
