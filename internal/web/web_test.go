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
