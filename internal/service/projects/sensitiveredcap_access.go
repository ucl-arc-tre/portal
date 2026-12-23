package projects

import (
	"slices"

	"github.com/ucl-arc-tre/portal/internal/types"
)

type RedcapProjectID = int

// Maps TRE project names to an array of REDCap project IDs they have access to
type ProjectTRERedcapAccess map[string][]RedcapProjectID

type redcapAccessRow struct {
	// TRE project name
	Name string

	// Redcap pid that the TRE project has access to
	RedcapProjectID *int
}

func (s *Service) SensitiveRedcapAccess() (ProjectTRERedcapAccess, error) {
	var access []redcapAccessRow
	err := s.db.Model(&types.ProjectTRE{}).
		Scopes(liveProjectTREs).
		Select("projects.name AS name, psr.redcap_project_id AS redcap_project_id").
		Joins("LEFT JOIN project_tres_project_sensitive_redcaps j ON j.project_tre_id = project_tres.id").
		Joins(`
    		LEFT JOIN project_sensitive_redcaps psr ON psr.id = j.project_sensitive_redcap_id
         		AND psr.deleted_at IS NULL AND psr.status = ? AND psr.redcap_project_id IS NOT NULL
         		AND psr.project_id IN (SELECT id FROM projects WHERE deleted_at IS NULL)
		`, types.ProjectSensitiveRedcapStatusDeployed).
		Scan(&access).
		Error
	if err != nil {
		return nil, types.NewErrFromGorm(err, "failed to retrieve REDCap Access")
	}

	out := ProjectTRERedcapAccess{}
	for _, p := range access {
		if _, exists := out[p.Name]; !exists {
			out[p.Name] = []int{}
		}
		if p.RedcapProjectID != nil {
			out[p.Name] = append(out[p.Name], *p.RedcapProjectID)
		}
	}

	for _, v := range out {
		slices.Sort(v)
	}

	return out, nil
}
