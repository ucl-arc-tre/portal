// Package fakeredcap is an in-memory fake of the REDCap API, covering only the
// methods the Portal uses. It is used by unit tests and by the dev environment.
//
// Its responses mirror those observed from REDCap 17.4.6:
//   - create project (super token + content=project + data): HTTP 200 with a
//     bare 32-character uppercase hex project token as the body
//   - export project info (project token + content=project): HTTP 200 with JSON
//   - errors: JSON {"error": "..."} with 400 (invalid input) or 403 (invalid token)
package fakeredcap

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// SuperToken is the only super API token the fake accepts
const SuperToken = "0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF"

type Mode string

const (
	ModeOK         Mode = "ok"          // behave like a healthy REDCap
	ModeError      Mode = "error"       // reject create requests (400), so no project is created
	ModeTimeout    Mode = "timeout"     // hang on create until the client disconnects; no project is created
	ModeExportFail Mode = "export-fail" // create the project, then fail export requests (500)
)

var modes = []Mode{ModeOK, ModeError, ModeTimeout, ModeExportFail}

func ParseMode(s string) (Mode, error) {
	if s == "" {
		return ModeOK, nil
	}
	for _, m := range modes {
		if string(m) == s {
			return m, nil
		}
	}
	return "", fmt.Errorf("unknown fakeredcap mode %q", s)
}

type Project struct {
	ID      int
	Title   string
	Purpose int
	Notes   string
}

// Fake implements http.Handler.
type Fake struct {
	mu          sync.Mutex
	mode        Mode
	nextID      int
	projects    map[string]Project // project token -> project
	createCalls int
}

func NewFake() *Fake {
	return &Fake{mode: ModeOK, nextID: 1, projects: map[string]Project{}}
}

// NewServer starts a fake on a test HTTP server, closed when the test ends.
// Use server.URL as the REDCap base URL; the API is served at /api/
func NewServer(t *testing.T) (*Fake, *httptest.Server) {
	t.Helper()
	fake := NewFake()
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return fake, server
}

// SetNextID sets the ID of the next project created. The dev server uses it so
// that IDs are not reused after a restart
func (f *Fake) SetNextID(id int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID = id
}

func (f *Fake) SetMode(mode Mode) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mode = mode
}

// CreateCalls returns the number of create requests received with a valid super
// token, including ones that failed because of the mode
func (f *Fake) CreateCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.createCalls
}

// Projects returns the projects created so far, ordered by ID
func (f *Fake) Projects() []Project {
	f.mu.Lock()
	defer f.mu.Unlock()
	projects := make([]Project, 0, len(f.projects))
	for _, p := range f.projects {
		projects = append(projects, p)
	}
	slices.SortFunc(projects, func(a, b Project) int { return a.ID - b.ID })
	return projects
}

func (f *Fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.URL.Path != "/api/" {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if err := r.ParseForm(); err != nil {
		writeError(w, http.StatusBadRequest, "invalid form data")
		return
	}
	if content := r.PostForm.Get("content"); content != "project" {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("content %q is not supported by fakeredcap", content))
		return
	}

	token := r.PostForm.Get("token")
	switch {
	case token == SuperToken:
		f.createProject(w, r)
	case f.projectByToken(token) != nil:
		f.exportProject(w, token)
	default:
		writeError(w, http.StatusForbidden, "You do not have permissions to use the API")
	}
}

func (f *Fake) createProject(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.createCalls++
	mode := f.mode
	f.mu.Unlock()

	switch mode {
	case ModeError:
		writeError(w, http.StatusBadRequest, "fakeredcap: create rejected (mode=error)")
		return
	case ModeTimeout:
		<-r.Context().Done() // hang until the client gives up
		return
	}

	project, ok := parseCreateData(r.PostForm.Get("data"))
	if !ok {
		writeError(w, http.StatusBadRequest, "One or more components are missing in your input data. "+
			"The following attributes are required: project_title, purpose. "+
			"Also, 'purpose' must have a value of 0, 1, 2, 3, or 4.")
		return
	}

	token := newProjectToken()
	f.mu.Lock()
	project.ID = f.nextID
	f.nextID++
	f.projects[token] = project
	f.mu.Unlock()

	w.Header().Set("Content-Type", "text/html; charset=utf-8") // REDCap returns the token as plain text
	_, _ = fmt.Fprint(w, token)
}

func (f *Fake) exportProject(w http.ResponseWriter, token string) {
	f.mu.Lock()
	mode := f.mode
	f.mu.Unlock()
	if mode == ModeExportFail {
		writeError(w, http.StatusInternalServerError, "fakeredcap: export failed (mode=export-fail)")
		return
	}
	project := f.projectByToken(token)
	writeJSON(w, http.StatusOK, map[string]any{
		"project_id":    project.ID,
		"project_title": project.Title,
		"purpose":       project.Purpose,
		"purpose_other": "",
		"project_notes": project.Notes,
		"in_production": 0,
	})
}

func (f *Fake) projectByToken(token string) *Project {
	f.mu.Lock()
	defer f.mu.Unlock()
	if project, ok := f.projects[token]; ok {
		return &project
	}
	return nil
}

// parseCreateData parses REDCap's `data` field: a JSON array with one project.
// Like REDCap, purpose may be a number or a numeric string and must be 0-4
func parseCreateData(data string) (Project, bool) {
	var items []struct {
		Title   string          `json:"project_title"`
		Purpose json.RawMessage `json:"purpose"`
		Notes   string          `json:"project_notes"`
	}
	if err := json.Unmarshal([]byte(data), &items); err != nil || len(items) != 1 || items[0].Title == "" {
		return Project{}, false
	}
	purpose, ok := parsePurpose(items[0].Purpose)
	if !ok {
		return Project{}, false
	}
	return Project{Title: items[0].Title, Purpose: purpose, Notes: items[0].Notes}, true
}

func parsePurpose(raw json.RawMessage) (int, bool) {
	var value string
	var number int
	if err := json.Unmarshal(raw, &number); err == nil {
		value = strconv.Itoa(number)
	} else if err := json.Unmarshal(raw, &value); err != nil {
		return 0, false
	}
	purpose, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || purpose < 0 || purpose > 4 {
		return 0, false
	}
	return purpose, true
}

func newProjectToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return strings.ToUpper(hex.EncodeToString(b))
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
