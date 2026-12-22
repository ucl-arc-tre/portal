package tre

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	openapi "github.com/ucl-arc-tre/portal/internal/openapi/tre"
	"github.com/ucl-arc-tre/portal/internal/service/projects"
)

func TestToApiRedcapAccessProjects(t *testing.T) {
	t.Run("sorted by name, ids kept", func(t *testing.T) {
		got := toApiRedcapAccessProjects(projects.ProjectTRERedcapAccess{"b": {1}, "a": {2, 3}})
		assert.Equal(t, []openapi.RedcapAccessProject{
			{Name: "a", RedcapProjectIds: []int{2, 3}},
			{Name: "b", RedcapProjectIds: []int{1}},
		}, got)
	})
	t.Run("empty lists serialise as []", func(t *testing.T) {
		got, err := json.Marshal(toApiRedcapAccessProjects(projects.ProjectTRERedcapAccess{"a": {}}))
		require.NoError(t, err)
		assert.JSONEq(t, `[{"name":"a","redcap_project_ids":[]}]`, string(got))
	})
	t.Run("nil ids serialise as []", func(t *testing.T) {
		got, err := json.Marshal(toApiRedcapAccessProjects(projects.ProjectTRERedcapAccess{"a": nil}))
		require.NoError(t, err)
		assert.JSONEq(t, `[{"name":"a","redcap_project_ids":[]}]`, string(got))
	})
	t.Run("no projects serialises as []", func(t *testing.T) {
		got, err := json.Marshal(toApiRedcapAccessProjects(nil))
		require.NoError(t, err)
		assert.JSONEq(t, `[]`, string(got))
	})
}

func TestRedcapAccessETag(t *testing.T) {
	base := []openapi.RedcapAccessProject{{Name: "a", RedcapProjectIds: []int{12, 15}}}
	t.Run("stable and well-formed", func(t *testing.T) {
		first, err := redcapAccessETag(base)
		require.NoError(t, err)
		second, err := redcapAccessETag(base)
		require.NoError(t, err)
		assert.Equal(t, first, second)
		assert.Regexp(t, `^W/"[0-9a-f]{64}"$`, first) // weak ETag: W/ + quoted hex sha256
	})

	t.Run("same content from a map gives the same etag", func(t *testing.T) {
		// map iteration order is random; run conversion + etag several times
		access := projects.ProjectTRERedcapAccess{"a": {1}, "b": {2}, "c": {3}}
		want, err := redcapAccessETag(toApiRedcapAccessProjects(access))
		require.NoError(t, err)
		for range 20 {
			got, err := redcapAccessETag(toApiRedcapAccessProjects(access))
			require.NoError(t, err)
			assert.Equal(t, want, got)
		}
	})

	t.Run("etag changes with content", func(t *testing.T) {
		baseETag, err := redcapAccessETag(base)
		require.NoError(t, err)

		for _, tc := range []struct {
			name    string
			variant []openapi.RedcapAccessProject
		}{
			{"pid added", []openapi.RedcapAccessProject{{Name: "a", RedcapProjectIds: []int{12, 15, 16}}}},
			{"pid removed", []openapi.RedcapAccessProject{{Name: "a", RedcapProjectIds: []int{12}}}},
			{"project added", append(base, openapi.RedcapAccessProject{Name: "b", RedcapProjectIds: []int{}})},
			{"project renamed", []openapi.RedcapAccessProject{{Name: "z", RedcapProjectIds: []int{12, 15}}}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				got, err := redcapAccessETag(tc.variant)
				require.NoError(t, err)
				assert.NotEqual(t, baseETag, got)
			})
		}
	})
}

func TestIfNoneMatch(t *testing.T) {
	etag := `W/"abc"`

	for _, tc := range []struct {
		name   string
		header string
		want   bool
	}{
		{"empty", "", false},
		{"weak exact", `W/"abc"`, true},
		{"strong form", `"abc"`, true},
		{"list match", `"x", W/"abc"`, true},
		{"list no spaces", `"x",W/"abc"`, true},
		{"stale", `W/"x"`, false},
		{"wildcard", `*`, true},
		{"unquoted", `abc`, false},
		{"prefix only", `W/"ab"`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, ifNoneMatch(tc.header, etag))
		})
	}
}
