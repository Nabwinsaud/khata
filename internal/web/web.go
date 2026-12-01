// Package web serves the HTMX UI (HTML pages and fragments) and a small JSON API.
package web

import (
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"

	"github.com/Nabwinsaud/khata/internal/ledger"
	"github.com/Nabwinsaud/khata/internal/store"
)

//go:embed templates/*.html
var templateFS embed.FS

type Server struct {
	store   *store.Store
	tmpl    *template.Template
	log     *slog.Logger
	version string
}

func New(s *store.Store, log *slog.Logger) *Server {
	funcs := template.FuncMap{
		"neg": func(p ledger.Paisa) bool { return p < 0 },
		"abs": func(p ledger.Paisa) ledger.Paisa {
			if p < 0 {
				return -p
			}
			return p
		},
		"name": func(g ledger.Group, id string) string {
			for _, m := range g.Members {
				if m.ID == id {
					return m.Name
				}
			}
			return "?"
		},
	}
	t := template.Must(template.New("").Funcs(funcs).ParseFS(templateFS, "templates/*.html"))
	info, ok := debug.ReadBuildInfo()
	return &Server{store: s, tmpl: t, log: log, version: buildVersion(info, ok)}
}

const (
	shortRevisionLen = 7
	devVersion       = "dev"
)

// buildVersion returns the short git commit the binary was built from, or
// devVersion when the build carries no VCS stamp (e.g. go run, go test).
func buildVersion(info *debug.BuildInfo, ok bool) string {
	if !ok || info == nil {
		return devVersion
	}
	for _, setting := range info.Settings {
		if setting.Key != "vcs.revision" {
			continue
		}
		if setting.Value == "" {
			return devVersion
		}
		if len(setting.Value) > shortRevisionLen {
			return setting.Value[:shortRevisionLen]
		}
		return setting.Value
	}
	return devVersion
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.index)
	mux.HandleFunc("POST /groups", s.createGroup)
	mux.HandleFunc("GET /groups/{id}", s.groupPage)
	mux.HandleFunc("POST /groups/{id}/expenses", s.addExpense)

	mux.HandleFunc("GET /api/groups", s.apiGroups)
	mux.HandleFunc("GET /api/groups/{id}", s.apiGroup)
	mux.HandleFunc("POST /api/groups/{id}/expenses", s.apiAddExpense)

	mux.HandleFunc("GET /healthz", s.healthz)
	return s.logRequests(mux)
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.log.Info("request", "method", r.Method, "path", r.URL.Path)
		next.ServeHTTP(w, r)
	})
}

// ---------------------------------------------------------------- HTML

type groupView struct {
	Group    ledger.Group
	Expenses []ledger.Expense
	Sheet    []ledger.Line
	Total    ledger.Paisa
	Error    string
}

func (s *Server) render(w http.ResponseWriter, status int, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := s.tmpl.ExecuteTemplate(w, name, data); err != nil {
		s.log.Error("render", "template", name, "err", err)
	}
}

func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	s.render(w, http.StatusOK, "index.html", map[string]any{"Groups": s.store.Groups()})
}

func (s *Server) createGroup(w http.ResponseWriter, r *http.Request) {
	_, err := s.store.CreateGroup(r.FormValue("name"), strings.Split(r.FormValue("members"), ","))
	data := map[string]any{"Groups": s.store.Groups()}
	if err != nil {
		data["Error"] = err.Error()
		s.render(w, http.StatusUnprocessableEntity, "groups", data)
		return
	}
	s.render(w, http.StatusOK, "groups", data)
}

func (s *Server) view(id string) (groupView, error) {
	g, err := s.store.Group(id)
	if err != nil {
		return groupView{}, err
	}
	es, err := s.store.Expenses(id)
	if err != nil {
		return groupView{}, err
	}
	return groupView{Group: g, Expenses: es, Sheet: ledger.Sheet(g, es), Total: ledger.Total(es)}, nil
}

func (s *Server) groupPage(w http.ResponseWriter, r *http.Request) {
	v, err := s.view(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	s.render(w, http.StatusOK, "group.html", v)
}

func (s *Server) addExpense(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	amount, err := ledger.ParseNPR(r.FormValue("amount"))
	if err == nil {
		_, err = s.store.AddExpense(id, r.FormValue("paid_by"), r.FormValue("description"), amount)
	}
	v, verr := s.view(id)
	if verr != nil {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		v.Error = err.Error()
		s.render(w, http.StatusUnprocessableEntity, "ledger", v)
		return
	}
	s.render(w, http.StatusOK, "ledger", v)
}

// ---------------------------------------------------------------- JSON API

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	status := http.StatusUnprocessableEntity
	if errors.Is(err, store.ErrNotFound) {
		status = http.StatusNotFound
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

type health struct {
	Status  string `json:"status"`
	Version string `json:"version"`
}

// healthz only reports values fixed at startup, so it has no failure path.
func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, health{Status: "ok", Version: s.version})
}

func (s *Server) apiGroups(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.store.Groups())
}

func (s *Server) apiGroup(w http.ResponseWriter, r *http.Request) {
	v, err := s.view(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"group":       v.Group,
		"expenses":    v.Expenses,
		"balances":    v.Sheet,
		"total_spent": v.Total.Decimal(),
	})
}

func (s *Server) apiAddExpense(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PaidBy      string `json:"paid_by"`
		Description string `json:"description"`
		Amount      string `json:"amount"` // rupees as a string, e.g. "120.50"; never a float
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	amount, err := ledger.ParseNPR(in.Amount)
	if err != nil {
		writeErr(w, err)
		return
	}
	e, err := s.store.AddExpense(r.PathValue("id"), in.PaidBy, in.Description, amount)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, e)
}
