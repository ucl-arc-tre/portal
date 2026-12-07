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
)

var (
	ErrNotCreated       = errors.New("redcap: project not created")
	ErrOutcomeUnknown   = errors.New("redcap: project creation outcome unknown")
	projectTokenPattern = regexp.MustCompile(`^[0-9A-F]{32}$`)
)

const (
	PurposeResearch = 2
	maxResponseBody = 64 << 10 // 64 KiB
)

type ProjectSpec struct {
	Title           string
	Notes           string
	PortalProjectID uuid.UUID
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

type Client struct {
	apiURL     string // e.g. http://redcap-app:8080/api/
	superToken string
	http       *http.Client
}

func NewClient(baseURL, superToken string, timeout time.Duration) *Client {
	return &Client{
		apiURL:     strings.TrimRight(baseURL, "/") + "/api/",
		superToken: superToken,
		http:       &http.Client{Timeout: timeout},
	}
}

func (c *Client) CreateProject(ctx context.Context, spec ProjectSpec) (int, error) {
	data, err := json.Marshal([]createProjectData{{
		ProjectTitle: spec.Title,
		Purpose:      PurposeResearch,
		ProjectNotes: spec.Notes,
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
		return 0, fmt.Errorf("%w: create request:  %v", ErrOutcomeUnknown, err)
	}
	if status != http.StatusOK {
		return 0, fmt.Errorf("%w: HTTP %d: %s", ErrNotCreated, status, errorMessage(body))
	}

	projectToken := strings.TrimSpace(string(body))
	if !projectTokenPattern.MatchString(projectToken) {
		// 200 but not a valid project token; something weird happened
		return 0, fmt.Errorf("%w: unexpected create response (%d bytes)", ErrOutcomeUnknown, len(body))
	}

	projectID, err := c.exportProjectID(ctx, projectToken)
	if err != nil {
		return 0, fmt.Errorf("%w: project created but ID lookup failed: %v", ErrOutcomeUnknown, err)
	}
	return projectID, nil
}

// exportProjectID uses the new project's token once to read its ID, then the token is dropped
func (c *Client) exportProjectID(ctx context.Context, projectToken string) (int, error) {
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

func (c *Client) post(ctx context.Context, form url.Values) (int, []byte, error) {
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
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		return 0, nil, err
	}
	return resp.StatusCode, body, nil
}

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
