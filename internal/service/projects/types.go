package projects

import (
	"time"

	"github.com/google/uuid"
	"github.com/ucl-arc-tre/portal/internal/controller/entra"
	"github.com/ucl-arc-tre/portal/internal/types"
	"gorm.io/gorm"
)

type GenericProject struct {
	ID               uuid.UUID
	StudyId          uuid.UUID
	CreatedAt        time.Time
	UpdatedAt        time.Time
	DeletedAt        gorm.DeletedAt
	Name             string
	CreatorUsername  types.Username
	Status           string
	EnvironmentName  string
	IsDeletable      bool
	LastAccessReview *time.Time
}

type QueryParams struct {
	FuzzyName *string
	Owner     *string // username, email, name
	Limit     int
	Offset    int
}

type DSHMemberImportRecord struct {
	ShareName         string
	Owner             string
	Caseref           int
	Member            string
	MemEmailAddress   string
	MemAccountEnabled bool
	MemAllDisabled    bool
	MemOutboundRights bool
}

func (d DSHMemberImportRecord) IsExternal() bool {
	return entra.IsExternalUsername(types.Username(d.MemEmailAddress))
}

type SensitiveRedcapLinkableProjects struct {
	TRE []types.ProjectTRE
	DSH []types.ProjectDSH
}
