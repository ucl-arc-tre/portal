package users

import (
	"time"

	openapi "github.com/ucl-arc-tre/portal/internal/openapi/web"
	"github.com/ucl-arc-tre/portal/internal/types"
)

type Email = string

type UserQueryParams struct {
	FuzzyUsernameEmailOrName *string
	Training                 *openapi.TrainingStatusFilter
	ApprovedResearcher       *bool
	Staff                    *bool
	Limit                    int
	Offset                   int
}

type ApprovedResearcherImportRecord struct {
	Username                types.Username
	AgreedToAgreement       bool
	NHSDTrainingCompletedAt *time.Time
}

type ApprovedResearcherExportRecord struct {
	Username                types.Username `gorm:"column:username"`
	AgreedToAgreementAt     time.Time      `gorm:"column:agreed_at"`
	NHSDTrainingCompletedAt time.Time      `gorm:"column:training_complete_at"`
}
