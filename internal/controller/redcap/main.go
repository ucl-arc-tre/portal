package redcap

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"github.com/ucl-arc-tre/portal/internal/config"
)

var (
	// ErrNotCreated means the project was definitely not created in REDCap, so creation may be retried
	ErrNotCreated = errors.New("redcap: project not created")
	// ErrOutcomeUnknown means the project may or may not exist in REDCap, retrying creation may
	// result in duplicate projects
	ErrOutcomeUnknown = errors.New("redcap: project creation outcome unknown")

	projectTokenPattern = regexp.MustCompile(`^[0-9A-F]{32}$`)
)

const (
	PurposeResearch = 2
	maxResponseBody = 64 << 10 // 64 KiB
)

type Interface interface {
	// CreateProject creates a project in REDCap and returns its REDCap project ID.
	// Errors wrap either ErrNotCreated or ErrOutcomeUnknown
	CreateProject(ctx context.Context, spec ProjectSpec) (int, error)
}

type ProjectSpec struct {
	Title           string
	PortalProjectID uuid.UUID
}

// Notes stored on the REDCap project, so ops can match it to the Portal project
func (s ProjectSpec) notes() string {
	return fmt.Sprintf("Created by ARC Portal. portal_project_id=%s", s.PortalProjectID)
}

// Field names as REDCap expects them in the `data` JSON array
type createProjectData struct {
	ProjectTitle string `json:"project_title"`
	Purpose      int    `json:"purpose"`
	ProjectNotes string `json:"project_notes,omitempty"`
}

type projectInfo struct {
	ProjectID int `json:"project_id"`
}

type apiError struct {
	Error string `json:"error"`
}

// Controller calls the REDCap API (a single form-encoded POST /api/ endpoint) with a super API token
type Controller struct {
	apiURL     string // e.g. http://redcap-app:8080/api/
	superToken string
	http       *http.Client // nil when the integration is disabled
}

func New() *Controller {
	cfg := config.Redcap()

	if !cfg.Enabled {
		log.Warn().Msg("REDCap integration disabled - nil controller")
		return &Controller{}
	}

	log.Debug().Str("url", cfg.URL).Dur("timeout", cfg.Timeout).Msg("Set up REDCap controller")
	return newController(cfg.URL, cfg.SuperToken, cfg.Timeout)
}

func newController(baseURL, superToken string, timeout time.Duration) *Controller {
	return &Controller{
		apiURL:     strings.TrimRight(baseURL, "/") + "/api/",
		superToken: superToken,
		http:       &http.Client{Timeout: timeout},
	}
}

func (c *Controller) CreateProject(ctx context.Context, spec ProjectSpec) (int, error) {
	if c.http == nil {
		return 0, fmt.Errorf("%w: REDCap integration disabled", ErrNotCreated)
	}

	data, err := json.Marshal([]createProjectData{{
		ProjectTitle: spec.Title,
		Purpose:      PurposeResearch,
		ProjectNotes: spec.notes(),
	}})
	if err != nil {
		return 0, fmt.Errorf("%w: encode data: %v", ErrNotCreated, err)
	}

	form := url.Values{
		"token":        {c.superToken},
		"content":      {"project"},
		"format":       {"json"},
		"returnFormat": {"json"},
		"data":         {string(data)},
	}
	status, body, err := c.post(ctx, form)
	if err != nil {
		if requestNeverSent(err) {
			return 0, fmt.Errorf("%w: %v", ErrNotCreated, err)
		}
		// Timeout or connection dropped after sending: REDCap may have created it
		return 0, fmt.Errorf("%w: create request: %v", ErrOutcomeUnknown, err)
	}
	switch {
	case status >= 400 && status < 500:
		// REDCap rejected the request (400 invalid input, 403 invalid token)
		return 0, fmt.Errorf("%w: HTTP %d: %s", ErrNotCreated, status, errorMessage(body))
	case status != http.StatusOK:
		// e.g. a 500 part way through creating the project
		return 0, fmt.Errorf("%w: HTTP %d: %s", ErrOutcomeUnknown, status, errorMessage(body))
	}

	projectToken := strings.TrimSpace(string(body))
	if !projectTokenPattern.MatchString(projectToken) {
		// Never include the body: it may contain a token
		return 0, fmt.Errorf("%w: unexpected create response (%d bytes)", ErrOutcomeUnknown, len(body))
	}

	projectID, err := c.exportProjectID(ctx, projectToken)
	if err != nil {
		return 0, fmt.Errorf("%w: project created but ID lookup failed: %v", ErrOutcomeUnknown, err)
	}
	return projectID, nil
}

// exportProjectID uses the new project's token once to read its ID, then the token is dropped
func (c *Controller) exportProjectID(ctx context.Context, projectToken string) (int, error) {
	form := url.Values{
		"token":        {projectToken},
		"content":      {"project"},
		"format":       {"json"},
		"returnFormat": {"json"},
	}
	status, body, err := c.post(ctx, form)
	if err != nil {
		return 0, err
	}
	if status != http.StatusOK {
		return 0, fmt.Errorf("HTTP %d: %s", status, errorMessage(body))
	}
	var info projectInfo
	if err := json.Unmarshal(body, &info); err != nil {
		return 0, fmt.Errorf("decode project info: %v", err)
	}
	if info.ProjectID <= 0 {
		return 0, errors.New("missing project_id in response")
	}
	return info.ProjectID, nil
}

func (c *Controller) post(ctx context.Context, form url.Values) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiURL, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			log.Err(err).Msg("Failed to close response body")
		}
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		return 0, nil, err
	}
	return resp.StatusCode, body, nil
}

// requestNeverSent reports errors where REDCap cannot have received the request,
// e.g. connection refused or a DNS failure
func requestNeverSent(err error) bool {
	var opErr *net.OpError
	if errors.As(err, &opErr) && opErr.Op == "dial" {
		return true
	}
	var dnsErr *net.DNSError
	return errors.As(err, &dnsErr)
}

func errorMessage(body []byte) string {
	var e apiError
	if json.Unmarshal(body, &e) == nil && e.Error != "" {
		return e.Error
	}
	return fmt.Sprintf("non-JSON error body (%d bytes)", len(body))
}
