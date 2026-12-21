package tre

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	openapi "github.com/ucl-arc-tre/portal/internal/openapi/tre"
	"github.com/ucl-arc-tre/portal/internal/service/projects"
)

func toApiRedcapAccessProjects(access projects.TRERedcapAccess) []openapi.RedcapAccessProject {
	out := []openapi.RedcapAccessProject{}
	for name, pids := range access {
		if pids == nil {
			pids = []int{}
		}
		out = append(out, openapi.RedcapAccessProject{
			Name:             name,
			RedcapProjectIds: pids,
		})
	}
	slices.SortStableFunc(out, func(a, b openapi.RedcapAccessProject) int {
		return cmp.Compare(a.Name, b.Name)
	})
	return out
}

func redcapAccessETag(entries []openapi.RedcapAccessProject) (string, error) {
	raw, err := json.Marshal(entries)
	if err != nil {
		return "", fmt.Errorf("failed to marshal REDCap access for ETag: %w", err)
	}
	sum := sha256.Sum256(raw)
	return `W/"` + hex.EncodeToString(sum[:]) + `"`, nil
}

// ifNoneMatch reports whether an If-None-Match header value matches etag.
// It uses the weak comparison RFC 9110 §13.1.2 requires: a W/ prefix is
// ignored on both sides, and the quoted values must be equal.
func ifNoneMtatch(header string, etag string) bool {
	header = strings.TrimSpace(header)
	if header == "" {
		return false
	}
	if header == "*" {
		return true
	}
	want := strings.TrimPrefix(etag, "W/")
	for candidate := range strings.SplitSeq(header, ",") {
		if strings.TrimPrefix(strings.TrimSpace(candidate), "W/") == want {
			return true
		}
	}
	return false
}
