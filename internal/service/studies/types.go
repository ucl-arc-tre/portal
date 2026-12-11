package studies

import (
	"context"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/ucl-arc-tre/portal/internal/graceful"
	openapi "github.com/ucl-arc-tre/portal/internal/openapi/web"
	"github.com/ucl-arc-tre/portal/internal/types"
	"gorm.io/gorm"
)

type StudyQueryParams struct {
	CaseRef        *int
	ApprovalStatus *openapi.StudyApprovalStatus
	FuzzyTitle     *string
	Owner          *string // username, email, name
	Administrator  *string // username, email, name
	Limit          int
	Offset         int
}

type AssetQueryParams struct {
	FuzzyTitle *string
	Expiry     *openapi.ExpiryFilter
	Sort       *openapi.SortOrder
	DateFrom   *openapi_types.Date // created on or after
	DateTo     *openapi_types.Date // created on or before
	Limit      int
	Offset     int
}

type ContractQueryParams struct {
	FuzzyTitleOrThirdParty *string
	Expiry                 *openapi.ExpiryFilter
	Sort                   *openapi.SortOrder
	DateFrom               *openapi_types.Date // starting on or after
	DateTo                 *openapi_types.Date // starting on or before
	Limit                  int
	Offset                 int
}

type ContractObject struct {
	Object types.S3Object
	Meta   types.ContractObjectMetadata
}

type StudyTransaction struct {
	ctx         context.Context
	db          *gorm.DB
	newIAAs     []types.User // Newly added study admins who require notifications
	removedIAAs []types.User // Removed study admins who require notifications
}

func (s *StudyTransaction) Rollback() {
	s.db.Rollback()
	s.newIAAs = []types.User{}
	s.removedIAAs = []types.User{}
}

func (s *StudyTransaction) RollbackOnPanic() {
	graceful.RollbackTransactionOnPanic(s.db)
}
