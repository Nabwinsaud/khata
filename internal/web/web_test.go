package web

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Nabwinsaud/khata/internal/store"
)

func setup(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	st := store.New()
	ts := httptest.NewServer(New(st, slog.New(slog.NewTextHandler(io.Discard, nil))).Routes())
	t.Cleanup(ts.Close)
	return ts, st
}

func TestIndexAndCreateGroup(t *testing.T) {
	ts, _ := setup(t)
	res, err := http.Get(ts.URL + "/")
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("index: %v %v", res, err)
	}
	res, _ = http.PostForm(ts.URL+"/groups", url.Values{"name": {"Flat"}, "members": {"Asha, Bikash"}})
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || !strings.Contains(string(body), "Flat") {
		t.Fatalf("create: %d %s", res.StatusCode, body)
	}
	res, _ = http.PostForm(ts.URL+"/groups", url.Values{"name": {"Solo"}, "members": {"Asha"}})
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("want 422, got %d", res.StatusCode)
	}
}

func TestAddExpenseFragment(t *testing.T) {
	ts, st := setup(t)
	g, _ := st.CreateGroup("Trip", []string{"Asha", "Bikash"})
	res, _ := http.PostForm(ts.URL+"/groups/"+g.ID+"/expenses", url.Values{
		"description": {"Momo"}, "amount": {"500"}, "paid_by": {g.Members[0].ID}})
	body, _ := io.ReadAll(res.Body)
	s := string(body)
	if res.StatusCode != 200 || !strings.Contains(s, "gets back Rs 250.00") || !strings.Contains(s, "owes Rs 250.00") {
		t.Fatalf("got %d %s", res.StatusCode, s)
	}
	if strings.Contains(s, "<html") {
		t.Fatal("HTMX endpoint must return a fragment, not a full page")
	}
	res, _ = http.PostForm(ts.URL+"/groups/"+g.ID+"/expenses", url.Values{
		"description": {"Momo"}, "amount": {"-5"}, "paid_by": {g.Members[0].ID}})
	if res.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("negative amount: got %d", res.StatusCode)
	}
}

func TestAPI(t *testing.T) {
	ts, st := setup(t)
	g, _ := st.CreateGroup("Trip", []string{"Asha", "Bikash", "Chandra"})
	payload := `{"paid_by":"` + g.Members[1].ID + `","description":"Jeep","amount":"100.00"}`
	res, _ := http.Post(ts.URL+"/api/groups/"+g.ID+"/expenses", "application/json", strings.NewReader(payload))
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("add: %d", res.StatusCode)
	}
	res, _ = http.Get(ts.URL + "/api/groups/" + g.ID)
	var out struct {
		Balances []struct {
			Amount int64 `json:"amount"`
		} `json:"balances"`
	}
	_ = json.NewDecoder(res.Body).Decode(&out)
	var sum int64
	for _, b := range out.Balances {
		sum += b.Amount
	}
	if len(out.Balances) != 3 || sum != 0 {
		t.Fatalf("balances %+v", out.Balances)
	}
	res, _ = http.Get(ts.URL + "/api/groups/missing")
	if res.StatusCode != 404 {
		t.Fatalf("missing group: %d", res.StatusCode)
	}
	res, _ = http.Post(ts.URL+"/api/groups/"+g.ID+"/expenses", "application/json", strings.NewReader(`{"amount":120.5}`))
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("float amount must be rejected: %d", res.StatusCode)
	}
}
