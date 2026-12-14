package projects

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"github.com/ucl-arc-tre/portal/internal/controller/redcap"
	"github.com/ucl-arc-tre/portal/internal/graceful"
	openapi "github.com/ucl-arc-tre/portal/internal/openapi/web"
	"github.com/ucl-arc-tre/portal/internal/rbac"
	"github.com/ucl-arc-tre/portal/internal/service/audit"
	"github.com/ucl-arc-tre/portal/internal/service/environments"
	"github.com/ucl-arc-tre/portal/internal/types"
	"github.com/ucl-arc-tre/portal/internal/validation"
	"gorm.io/gorm"
)

func (s *Service) sensitiveRedcapQuery() *gorm.DB {
	return s.db.Model(&types.ProjectSensitiveRedcap{}).
		Where("project_id IN (?)", s.db.Model(&types.Project{}).Select("id")).
		Preload("ProjectsTRE").Preload("ProjectsDSH").Preload("Project.Study.Owner").Preload("Project.Environment").Preload("Project.ProjectAssets.Asset")
}

func (s *Service) ProjectSensitiveRedcapById(projectId uuid.UUID) (*types.ProjectSensitiveRedcap, error) {
	project := types.ProjectSensitiveRedcap{}
	err := s.sensitiveRedcapQuery().Where("project_id = ?", projectId).First(&project).Error
	return &project, types.NewErrFromGorm(err, "failed to retrieve REDCap tier 3 project")
}

func (s *Service) AllProjectsSensitiveRedcap() ([]types.ProjectSensitiveRedcap, error) {
	projects := []types.ProjectSensitiveRedcap{}
	err := s.sensitiveRedcapQuery().Order("created_at DESC").Find(&projects).Error
	return projects, types.NewErrFromGorm(err, "failed to retrieve REDCap tier 3 projects")
}

func (s *Service) ProjectsSensitiveRedcapByIds(projectIds ...uuid.UUID) ([]types.ProjectSensitiveRedcap, error) {
	projects := []types.ProjectSensitiveRedcap{}
	if len(projectIds) == 0 {
		return projects, nil
	}
	err := s.sensitiveRedcapQuery().Where("project_id IN ?", projectIds).Order("created_at DESC").Find(&projects).Error
	return projects, types.NewErrFromGorm(err, "failed to retrieve REDCap tier 3 projects")
}

func (s *Service) CreateProjectSensitiveRedcap(creator types.User, studyId uuid.UUID, data openapi.ProjectSensitiveRedcapRequest) error {
	if !validation.SensitiveRedcapProjectNamePattern.MatchString(data.Name) {
		return types.NewErrClientInvalidObject("Project name must be 4-14 characters long and contain only lowercase letters and numbers")
	}
	if err := s.validateProjectNameUniqueness(data.Name); err != nil {
		return err
	}
	environment, err := s.environments.SensitiveRedcap()
	if err != nil {
		return err
	}
	if err := s.validateAssets(data.AssetIds, studyId, environment.Tier); err != nil {
		return err
	}
	var study types.Study
	if err := s.db.First(&study, "id = ?", studyId).Error; err != nil {
		return types.NewErrFromGorm(err, "failed to fetch study")
	}

	tx := s.db.Begin()
	defer graceful.RollbackTransactionOnPanic(tx)
	if err := tx.Error; err != nil {
		return types.NewErrFromGorm(err, "failed to begin create project transaction")
	}
	linkableProjects, err := s.redcapLinkableProjects(tx, creator, study.ID, data.ProjectTreIds, data.ProjectDshIds)
	if err != nil {
		tx.Rollback()
		return err
	}
	project := types.Project{
		Name:          data.Name,
		CreatorUserID: creator.ID,
		StudyID:       study.ID,
		EnvironmentID: environment.ID,
	}
	if err := tx.Create(&project).Error; err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(err, "failed to create project")
	}
	redcapProject := types.ProjectSensitiveRedcap{
		ProjectID:   project.ID,
		Description: data.Description,
		ProjectsTRE: linkableProjects.TRE,
		ProjectsDSH: linkableProjects.DSH,
		Status:      types.ProjectSensitiveRedcapStatusIncomplete,
	}
	if err := tx.Omit("ProjectsTRE.*", "ProjectsDSH.*").Create(&redcapProject).Error; err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(err, "failed to create REDCap tier 3 project")
	}
	if err := s.createOrUpdateProjectAssets(tx, project.ID, data); err != nil {
		tx.Rollback()
		return err
	}
	if err := audit.LogProjectCreation(tx, creator, project); err != nil {
		tx.Rollback()
		return err
	}
	if _, err := rbac.AddProjectSensitiveRedcapOwnerRole(study.ID, project.ID); err != nil {
		tx.Rollback()
		return err
	}
	return types.NewErrFromGorm(tx.Commit().Error, "failed to commit create project transaction")
}

func (s *Service) UpdateProjectSensitiveRedcap(updater types.User, projectId uuid.UUID, data openapi.ProjectSensitiveRedcapUpdate) error {
	environment, err := s.environments.SensitiveRedcap()
	if err != nil {
		return err
	}
	var existing types.ProjectSensitiveRedcap
	if result := s.db.Preload("Project.Study").Where("project_id = ?", projectId).Find(&existing); result.Error != nil {
		return types.NewErrFromGorm(result.Error, "failed to get existing sensitive redcap project")
	} else if result.RowsAffected == 0 {
		return types.NewNotFoundError("failed to find sensitive redcap project")
	}
	if !sensitiveRedcapIsEditable(existing.Status) {
		return types.NewErrClientInvalidObjectF("project cannot be edited while its REDCap status is '%s'", existing.Status)
	}
	if err := s.validateAssets(data.AssetIds, existing.Project.StudyID, environment.Tier); err != nil {
		return err
	}
	tx := s.db.Begin()
	defer graceful.RollbackTransactionOnPanic(tx)
	if err := tx.Error; err != nil {
		return types.NewErrFromGorm(err, "failed to begin update sensitive redcap project transaction")
	}
	if err := s.createOrUpdateProjectAssets(tx, existing.Project.ID, data); err != nil {
		tx.Rollback()
		return err
	}
	linkableProjects, err := s.redcapLinkableProjects(tx, updater, existing.Project.StudyID, data.ProjectTreIds, data.ProjectDshIds)
	if err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Model(&existing).Omit("ProjectsTRE.*").Association("ProjectsTRE").Replace(linkableProjects.TRE); err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(err, "failed to update linked TRE projects")
	}
	if err := tx.Model(&existing).Omit("ProjectsDSH.*").Association("ProjectsDSH").Replace(linkableProjects.DSH); err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(err, "failed to update linked DSH projects")
	}
	if err := tx.Model(&existing).Update("description", data.Description).Error; err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(err, "failed to update REDCap tier 3 project")
	}
	return types.NewErrFromGorm(tx.Commit().Error, "failed to commit create project transaction")
}

// Projects being created in REDCap, or needing manual reconciliation, must not change underneath it
func sensitiveRedcapIsEditable(status types.ProjectSensitiveRedcapStatus) bool {
	return status == types.ProjectSensitiveRedcapStatusIncomplete || status == types.ProjectSensitiveRedcapStatusDeployed
}

// Minimum wait after a failed REDCap creation before another attempt
const redcapCreationCooldown = 30 * time.Second

// DeployProjectSensitiveRedcapInRedcap creates the project in REDCap within the request.
func (s *Service) DeployProjectSensitiveRedcapInRedcap(ctx context.Context, user types.User, projectId uuid.UUID) (*types.ProjectSensitiveRedcap, error) {
	project, err := s.ProjectSensitiveRedcapById(projectId)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	if project.CreationFailedAt != nil {
		if wait := redcapCreationCooldown - now.Sub(*project.CreationFailedAt); wait > 0 {
			return nil, types.NewErrClientInvalidObjectF(
				"REDCap deployment failed recently, please wait %d seconds before trying again", int(math.Ceil(wait.Seconds())),
			)
		}
	}

	claim := s.db.Model(&types.ProjectSensitiveRedcap{}).
		Where("id = ? AND status = ?", project.ID, types.ProjectSensitiveRedcapStatusIncomplete).
		Where("creation_failed_at IS NULL OR creation_failed_at <= ?", now.Add(-redcapCreationCooldown)).
		Updates(map[string]any{"status": types.ProjectSensitiveRedcapStatusCreating, "creation_error": ""})
	if claim.Error != nil {
		return nil, types.NewErrFromGorm(claim.Error, "failed to claim project for REDCap creation")
	} else if claim.RowsAffected == 0 {
		return nil, types.NewErrInvalidObjectF("project must be incomplete and not cooling down to be created in REDCap")
	}

	// Don't let a client disconnect abort an in-flight create, which would make its outcome unknown
	redcapProjectID, err := s.redcap.CreateProject(context.WithoutCancel(ctx), redcap.ProjectSpec{
		Title:           project.Project.Name,
		PortalProjectID: project.ProjectID,
	})
	if err != nil {
		return nil, s.recordRedcapCreationFailure(project, err)
	}

	if err := s.recordRedcapCreationSuccess(user, project, redcapProjectID); err != nil {
		// The project exists in REDCap but could not be recorded
		return nil, s.recordRedcapCreationFailure(project, fmt.Errorf(
			"%w: created REDCap project %d but failed to record it: %v", redcap.ErrOutcomeUnknown, redcapProjectID, err,
		))
	}
	return s.ProjectSensitiveRedcapById(projectId)
}

func (s *Service) recordRedcapCreationSuccess(user types.User, project *types.ProjectSensitiveRedcap, redcapProjectID int) error {
	tx := s.db.Begin()
	defer graceful.RollbackTransactionOnPanic(tx)
	if err := tx.Error; err != nil {
		return types.NewErrFromGorm(err, "failed to begin transaction")
	}
	update := tx.Model(&types.ProjectSensitiveRedcap{}).
		Where("id = ? AND status = ?", project.ID, types.ProjectSensitiveRedcapStatusCreating).
		Updates(map[string]any{"status": types.ProjectSensitiveRedcapStatusDeployed, "redcap_project_id": redcapProjectID})
	if update.Error != nil {
		tx.Rollback()
		return types.NewErrFromGorm(update.Error, "failed to record REDCap project")
	} else if update.RowsAffected == 0 {
		tx.Rollback()
		return types.NewErrServerErrorF("project %s was no longer in status creating", project.ProjectID)
	}
	if err := audit.LogProjectSensitiveRedcapCreatedInRedcap(tx, user, project.Project, redcapProjectID); err != nil {
		tx.Rollback()
		return err
	}
	return types.NewErrFromGorm(tx.Commit().Error, "failed to commit REDCap project creation")
}

// recordRedcapCreationFailure stores the outcome of a failed creation and returns the error for the client
func (s *Service) recordRedcapCreationFailure(project *types.ProjectSensitiveRedcap, creationErr error) error {
	status := types.ProjectSensitiveRedcapStatusIncomplete
	update := s.db.Model(&types.ProjectSensitiveRedcap{}).
		Where("id = ? AND status = ?", project.ID, types.ProjectSensitiveRedcapStatusCreating).
		Updates(map[string]any{"status": status, "creation_error": creationErr.Error(), "creation_failed_at": time.Now()})

	log.Warn().Err(creationErr).
		Str("projectId", project.ProjectID.String()).
		Str("projectName", project.Project.Name).
		Str("newStatus", string(status)).
		Msg("Failed to create project in REDCap. Reverting project status.")
	if update.Error != nil {
		log.Err(update.Error).Str("projectId", project.ProjectID.String()).Msg("Failed to record REDCap creation failure")
	}
	return types.NewErrServerErrorF("failed to create REDCap project")
}

func (s *Service) redcapLinkableProjects(tx *gorm.DB, user types.User, studyId uuid.UUID, treProjectIds []string, dshProjectIds []string) (SensitiveRedcapLinkableProjects, error) {
	projects := SensitiveRedcapLinkableProjects{}
	ids, err := rbac.ProjectIDsWithRole(user, rbac.ProjectOwner)
	if err != nil {
		return projects, err
	}
	visibleProjects, err := s.Projects(QueryParams{}, []types.EnvironmentName{}, ids...)
	if err != nil {
		return projects, err
	}
	linkableProjects := []GenericProject{}
	for _, project := range visibleProjects {
		if project.StudyId == studyId {
			linkableProjects = append(linkableProjects, project)
		}
	}
	treIDs, err := validateRedcapLinkIDs(treProjectIds, linkableProjects, environments.TRE)
	if err != nil {
		return projects, err
	}
	if len(treIDs) > 0 {
		if err := tx.Where("project_id IN ?", treIDs).Find(&projects.TRE).Error; err != nil {
			return projects, types.NewErrFromGorm(err, "failed to load linked TRE projects")
		}
	}
	if len(projects.TRE) != len(treIDs) {
		return projects, types.NewErrClientInvalidObject("linked TRE project(s) unavailable")
	}
	dshIDs, err := validateRedcapLinkIDs(dshProjectIds, linkableProjects, environments.DSH)
	if err != nil {
		return projects, err
	}
	if len(dshIDs) > 0 {
		if err := tx.Where("project_id IN ?", dshIDs).Find(&projects.DSH).Error; err != nil {
			return projects, types.NewErrFromGorm(err, "failed to load linked DSH projects")
		}
	}
	if len(projects.DSH) != len(dshIDs) {
		return projects, types.NewErrClientInvalidObject("linked project(s) DSH unavailable")
	}
	return projects, nil
}

func validateRedcapLinkIDs(requested []string, accessible []GenericProject, environment types.EnvironmentName) ([]uuid.UUID, error) {
	allowed := map[uuid.UUID]bool{}
	for _, project := range accessible {
		if project.EnvironmentName == string(environment) {
			allowed[project.ID] = true
		}
	}
	ids := map[uuid.UUID]bool{}
	for _, value := range requested {
		id, err := uuid.Parse(value)
		if err != nil || !allowed[id] {
			return nil, types.NewErrClientInvalidObject("linked project is unavailable or not accessible")
		}
		ids[id] = true
	}
	return slices.Collect(maps.Keys(ids)), nil
}
