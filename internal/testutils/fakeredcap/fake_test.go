package fakeredcap

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var projectTokenPattern = regexp.MustCompile(`^[0-9A-F]{32}$`)

const validData = `[{"project_title":"proj","purpose":2,"project_notes":"notes"}]`

func post(t *testing.T, ctx context.Context, baseURL string, form url.Values) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/", strings.NewReader(form.Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close() //nolint:errcheck
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(body)
}

func createForm(token, data string) url.Values {
	return url.Values{"token": {token}, "content": {"project"}, "format": {"json"}, "data": {data}}
}

func exportForm(token string) url.Values {
	return url.Values{"token": {token}, "content": {"project"}, "format": {"json"}}
}

func errorMessage(t *testing.T, body string) string {
	t.Helper()
	var e struct {
		Error string `json:"error"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &e))
	require.NotEmpty(t, e.Error)
	return e.Error
}

func TestCreateAndExport(t *testing.T) {
	fake, server := NewServer(t)

	status, token := post(t, context.Background(), server.URL, createForm(SuperToken, validData))
	require.Equal(t, http.StatusOK, status)
	assert.Regexp(t, projectTokenPattern, token)

	status, body := post(t, context.Background(), server.URL, exportForm(token))
	require.Equal(t, http.StatusOK, status)
	var info map[string]any
	require.NoError(t, json.Unmarshal([]byte(body), &info))
	assert.Equal(t, float64(1), info["project_id"])
	assert.Equal(t, "proj", info["project_title"])
	assert.Equal(t, float64(2), info["purpose"])
	assert.Equal(t, "notes", info["project_notes"])

	assert.Equal(t, 1, fake.CreateCalls())
	assert.Equal(t, []Project{{ID: 1, Title: "proj", Purpose: 2, Notes: "notes"}}, fake.Projects())
}

// REDCap's project creation is not idempotent
func TestDuplicateTitlesCreateSeparateProjects(t *testing.T) {
	fake, server := NewServer(t)
	for range 2 {
		status, _ := post(t, context.Background(), server.URL, createForm(SuperToken, validData))
		require.Equal(t, http.StatusOK, status)
	}
	projects := fake.Projects()
	require.Len(t, projects, 2)
	assert.Equal(t, 1, projects[0].ID)
	assert.Equal(t, 2, projects[1].ID)
}

func TestInvalidCreateData(t *testing.T) {
	cases := map[string]string{
		"not json":         `not json`,
		"empty array":      `[]`,
		"missing title":    `[{"purpose":2}]`,
		"missing purpose":  `[{"project_title":"p"}]`,
		"purpose too high": `[{"project_title":"p","purpose":9}]`,
		"purpose not int":  `[{"project_title":"p","purpose":"research"}]`,
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			fake, server := NewServer(t)
			status, body := post(t, context.Background(), server.URL, createForm(SuperToken, data))
			assert.Equal(t, http.StatusBadRequest, status)
			assert.Contains(t, errorMessage(t, body), "project_title, purpose")
			assert.Empty(t, fake.Projects())
		})
	}
}

func TestInvalidTokens(t *testing.T) {
	fake, server := NewServer(t)
	for _, token := range []string{"", "WRONG", "0123456789ABCDEF0123456789ABCDEF"} { // pragma: allowlist secret
		status, body := post(t, context.Background(), server.URL, createForm(token, validData))
		assert.Equal(t, http.StatusForbidden, status)
		errorMessage(t, body)

		status, _ = post(t, context.Background(), server.URL, exportForm(token))
		assert.Equal(t, http.StatusForbidden, status)
	}
	assert.Equal(t, 0, fake.CreateCalls())
}

func TestModeError(t *testing.T) {
	fake, server := NewServer(t)
	fake.SetMode(ModeError)

	status, body := post(t, context.Background(), server.URL, createForm(SuperToken, validData))
	assert.Equal(t, http.StatusBadRequest, status)
	errorMessage(t, body)
	assert.Equal(t, 1, fake.CreateCalls())
	assert.Empty(t, fake.Projects())
}

func TestModeTimeout(t *testing.T) {
	fake, server := NewServer(t)
	fake.SetMode(ModeTimeout)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/api/",
		strings.NewReader(createForm(SuperToken, validData).Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	start := time.Now()
	_, err = http.DefaultClient.Do(req) //nolint:bodyclose // errors before a response exists
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(start), 2*time.Second)
	assert.Equal(t, 1, fake.CreateCalls())
	assert.Empty(t, fake.Projects())
}

func TestModeExportFail(t *testing.T) {
	fake, server := NewServer(t)
	fake.SetMode(ModeExportFail)

	status, token := post(t, context.Background(), server.URL, createForm(SuperToken, validData))
	require.Equal(t, http.StatusOK, status)
	assert.Len(t, fake.Projects(), 1) // project exists even though export will fail

	status, body := post(t, context.Background(), server.URL, exportForm(token))
	assert.Equal(t, http.StatusInternalServerError, status)
	errorMessage(t, body)
}
