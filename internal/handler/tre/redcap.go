package tre

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
	"github.com/ucl-arc-tre/portal/internal/config"
	openapi "github.com/ucl-arc-tre/portal/internal/openapi/tre"
	"github.com/ucl-arc-tre/portal/internal/service/projects"
)

func (h *Handler) GetSensitiveredcapAccess(ctx *gin.Context, params openapi.GetSensitiveredcapAccessParams) {
	access, err := h.projects.SensitiveRedcapAccess()
	if err != nil {
		setError(ctx, err)
		return
	}

	entries := toApiSensitiveRedcapAccessProjects(access)
	etag, err := redcapAccessETag(entries)
	if err != nil {
		log.Err(err).Msg("Failed to compute ETag")
		ctx.Status(http.StatusInternalServerError)
		return
	}

	ctx.Header("ETag", etag)
	ctx.Header("Cache-Control", "no-cache")
	notModified := params.IfNoneMatch != nil && ifNoneMatch(*params.IfNoneMatch, etag)

	log.Debug().
		Int("projects", len(access)).
		Str("etag", etag).
		Bool("notModified", notModified).
		Msg("Serving REDCap access list")

	if notModified {
		ctx.Status(http.StatusNotModified)
		return
	}
	ctx.JSON(http.StatusOK, openapi.SensitiveRedcapAccess{
		GeneratedAt: time.Now().UTC().Format(config.TimeFormat),
		Projects:    entries,
	})
}

func toApiSensitiveRedcapAccessProjects(access projects.ProjectTRERedcapAccess) []openapi.SensitiveRedcapAccessProject {
	out := []openapi.SensitiveRedcapAccessProject{}
	for name, pids := range access {
		if pids == nil {
			pids = []int{}
		}
		out = append(out, openapi.SensitiveRedcapAccessProject{
			Name:             name,
			RedcapProjectIds: pids,
		})
	}
	slices.SortStableFunc(out, func(a, b openapi.SensitiveRedcapAccessProject) int {
		return cmp.Compare(a.Name, b.Name)
	})
	return out
}

func redcapAccessETag(entries []openapi.SensitiveRedcapAccessProject) (string, error) {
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
func ifNoneMatch(header string, etag string) bool {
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
