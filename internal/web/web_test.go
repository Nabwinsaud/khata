package web

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/Nabwinsaud/khata/internal/ledger"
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

func TestBuildVersion(t *testing.T) {
	withRevision := func(rev string) *debug.BuildInfo {
		return &debug.BuildInfo{Settings: []debug.BuildSetting{
			{Key: "vcs", Value: "git"},
			{Key: "vcs.revision", Value: rev},
		}}
	}
	tests := []struct {
		name string
		info *debug.BuildInfo
		ok   bool
		want string
	}{
		{"full revision is shortened", withRevision("abc1234def5678abc1234def5678abc1234def56"), true, "abc1234"},
		{"seven chars kept", withRevision("abc1234"), true, "abc1234"},
		{"short revision kept whole", withRevision("abc12"), true, "abc12"},
		{"empty revision gives dev", withRevision(""), true, "dev"},
		{"missing revision gives dev", &debug.BuildInfo{Settings: []debug.BuildSetting{{Key: "vcs", Value: "git"}}}, true, "dev"},
		{"no build info gives dev", nil, false, "dev"},
		{"nil info with ok gives dev", nil, true, "dev"},
		{"not ok ignores info", withRevision("abc1234def"), false, "dev"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := buildVersion(tt.info, tt.ok); got != tt.want {
				t.Fatalf("buildVersion = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestHealthz(t *testing.T) {
	ts, _ := setup(t)
	res, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", res.StatusCode, body)
	}
	if ct := res.Header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content type = %q, want application/json", ct)
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("decode: %v; body = %s", err, body)
	}
	if len(got) != 2 {
		t.Fatalf("want exactly status and version, got %v", got)
	}
	if s, _ := got["status"].(string); s != "ok" {
		t.Fatalf("status = %v, want ok", got["status"])
	}
	if v, _ := got["version"].(string); v == "" {
		t.Fatalf("version = %v, want non-empty string", got["version"])
	}

	post, err := http.Post(ts.URL+"/healthz", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	post.Body.Close()
	if post.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST status = %d, want 405", post.StatusCode)
	}
}

// mustAddExpense records an expense directly in the store, bypassing HTTP.
func mustAddExpense(t *testing.T, st *store.Store, groupID, payerID, amount string) {
	t.Helper()
	p, err := ledger.ParseNPR(amount)
	if err != nil {
		t.Fatalf("ParseNPR(%q): %v", amount, err)
	}
	if _, err := st.AddExpense(groupID, payerID, "Test", p); err != nil {
		t.Fatalf("AddExpense: %v", err)
	}
}

// text strips tags and collapses whitespace so tests match rendered text, not markup.
func text(html string) string {
	var b strings.Builder
	inTag := false
	for _, r := range html {
		switch {
		case r == '<':
			inTag = true
		case r == '>':
			inTag = false
			b.WriteRune(' ')
		case !inTag:
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func getBody(t *testing.T, u string) (int, string) {
	t.Helper()
	res, err := http.Get(u)
	if err != nil {
		t.Fatalf("GET %s: %v", u, err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(body)
}

func TestGroupPage_ShowsTotalSpent(t *testing.T) {
	tests := []struct {
		name    string
		amounts []string
		want    string
	}{
		{"no expenses", nil, "Total spent: Rs 0.00"},
		{"two expenses", []string{"500.00", "750.50"}, "Total spent: Rs 1,250.50"},
		{"large total uses Paisa.String grouping", []string{"1000000.00", "234567.89"}, "Total spent: Rs 1,234,567.89"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts, st := setup(t)
			g, _ := st.CreateGroup("Flat", []string{"Asha", "Bikash"})
			for _, a := range tt.amounts {
				mustAddExpense(t, st, g.ID, g.Members[0].ID, a)
			}
			status, body := getBody(t, ts.URL+"/groups/"+g.ID)
			if status != http.StatusOK || !strings.Contains(text(body), tt.want) {
				t.Fatalf("status = %d, want 200 and %q; text = %s", status, tt.want, text(body))
			}
		})
	}
}

// ledgerSection returns the <section id="ledger"> element of a fragment.
func ledgerSection(t *testing.T, body string) string {
	t.Helper()
	start := strings.Index(body, `<section id="ledger">`)
	end := strings.LastIndex(body, "</section>")
	if start < 0 || end < start {
		t.Fatalf("no ledger section in %s", body)
	}
	return body[start:end]
}

func TestAddExpense_FragmentUpdatesTotal(t *testing.T) {
	ts, st := setup(t)
	g, _ := st.CreateGroup("Trip", []string{"Asha", "Bikash"})
	mustAddExpense(t, st, g.ID, g.Members[0].ID, "500.00")
	res, err := http.PostForm(ts.URL+"/groups/"+g.ID+"/expenses", url.Values{
		"description": {"Jeep"}, "amount": {"750.50"}, "paid_by": {g.Members[1].ID}})
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	s := string(body)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", res.StatusCode, s)
	}
	if strings.Contains(s, "<html") {
		t.Fatal("HTMX endpoint must return a fragment, not a full page")
	}
	if got := text(ledgerSection(t, s)); !strings.Contains(got, "Total spent: Rs 1,250.50") {
		t.Fatalf("ledger section missing updated total; text = %s", got)
	}
}

func TestAddExpense_InvalidKeepsTotal(t *testing.T) {
	tests := []struct {
		name   string
		amount string
		payer  func(g ledger.Group) string
	}{
		{"negative amount", "-5", func(g ledger.Group) string { return g.Members[0].ID }},
		{"unknown payer", "100", func(ledger.Group) string { return "nobody" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts, st := setup(t)
			g, _ := st.CreateGroup("Trip", []string{"Asha", "Bikash"})
			mustAddExpense(t, st, g.ID, g.Members[0].ID, "500.00")
			res, err := http.PostForm(ts.URL+"/groups/"+g.ID+"/expenses", url.Values{
				"description": {"Bad"}, "amount": {tt.amount}, "paid_by": {tt.payer(g)}})
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			body, _ := io.ReadAll(res.Body)
			if res.StatusCode != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422", res.StatusCode)
			}
			ledgerHTML := ledgerSection(t, string(body))
			if got := text(ledgerHTML); !strings.Contains(got, "Total spent: Rs 500.00") {
				t.Fatalf("total changed or missing; text = %s", got)
			}
			if !strings.Contains(ledgerHTML, `<p class="error" role="alert">`) {
				t.Fatalf("error line must be announced with role=alert; ledger = %s", ledgerHTML)
			}
		})
	}
}

// htmx 2 does not swap 4xx responses by default, so the page must opt in for
// 422 or the error fragment (and the total next to it) never reaches the user.
func TestGroupPage_Swaps422Fragments(t *testing.T) {
	ts, st := setup(t)
	g, _ := st.CreateGroup("Trip", []string{"Asha", "Bikash"})
	status, body := getBody(t, ts.URL+"/groups/"+g.ID)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}
	for _, want := range []string{"htmx:beforeSwap", "status === 422", "shouldSwap = true"} {
		if !strings.Contains(body, want) {
			t.Fatalf("group page missing 422 swap hook %q", want)
		}
	}
}

func TestAPIGroup_TotalSpent(t *testing.T) {
	tests := []struct {
		name    string
		amounts []string
		want    string
	}{
		{"no expenses", nil, "0.00"},
		{"two expenses", []string{"500.00", "750.50"}, "1250.50"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts, st := setup(t)
			g, _ := st.CreateGroup("Flat", []string{"Asha", "Bikash"})
			for _, a := range tt.amounts {
				mustAddExpense(t, st, g.ID, g.Members[0].ID, a)
			}
			status, body := getBody(t, ts.URL+"/api/groups/"+g.ID)
			if status != http.StatusOK {
				t.Fatalf("status = %d, want 200; body = %s", status, body)
			}
			var out map[string]any
			if err := json.Unmarshal([]byte(body), &out); err != nil {
				t.Fatalf("decode: %v; body = %s", err, body)
			}
			got, ok := out["total_spent"].(string)
			if !ok || got != tt.want {
				t.Fatalf("total_spent = %#v (%T), want string %q", out["total_spent"], out["total_spent"], tt.want)
			}
			for _, k := range []string{"group", "expenses", "balances"} {
				if _, ok := out[k]; !ok {
					t.Fatalf("missing existing key %q; body = %s", k, body)
				}
			}
		})
	}
}

func TestAPIGroup_NotFound(t *testing.T) {
	ts, _ := setup(t)
	status, body := getBody(t, ts.URL+"/api/groups/missing")
	if status != http.StatusNotFound || !strings.Contains(body, `"error"`) {
		t.Fatalf("status = %d, want 404 with error body; body = %s", status, body)
	}
}

func TestTotalSpent_ScopedToGroup(t *testing.T) {
	ts, st := setup(t)
	a, _ := st.CreateGroup("Flat", []string{"Asha", "Bikash"})
	b, _ := st.CreateGroup("Trip", []string{"Chandra", "Bikash"})
	mustAddExpense(t, st, a.ID, a.Members[0].ID, "500.00")
	mustAddExpense(t, st, b.ID, b.Members[0].ID, "999.99")
	mustAddExpense(t, st, b.ID, b.Members[1].ID, "1.01")

	if _, body := getBody(t, ts.URL+"/groups/"+a.ID); !strings.Contains(text(body), "Total spent: Rs 500.00") {
		t.Fatalf("group A page: text = %s", text(body))
	}
	if _, body := getBody(t, ts.URL+"/groups/"+b.ID); !strings.Contains(text(body), "Total spent: Rs 1,001.00") {
		t.Fatalf("group B page: text = %s", text(body))
	}
	_, body := getBody(t, ts.URL+"/api/groups/"+a.ID)
	if !strings.Contains(body, `"total_spent":"500.00"`) {
		t.Fatalf("group A API: body = %s", body)
	}
}
