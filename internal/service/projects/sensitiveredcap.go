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
	"gorm.io/gorm/clause"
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
	if len(linkableProjects.TRE) > 0 || len(linkableProjects.DSH) > 0 {
		if err := audit.LogProjectSensitiveRedcapLinks(tx, creator, project, linkableProjects.TRE, linkableProjects.DSH); err != nil {
			tx.Rollback()
			return err
		}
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
	if result := s.db.Preload("Project.Study").Preload("ProjectsTRE").Preload("ProjectsDSH").Where("project_id = ?", projectId).Find(&existing); result.Error != nil {
		return types.NewErrFromGorm(result.Error, "failed to get existing sensitive redcap project")
	} else if result.RowsAffected == 0 {
		return types.NewNotFoundError("failed to find sensitive redcap project")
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
	linksChanged := !sameLinkedProjects(existing.ProjectsTRE, linkableProjects.TRE, func(p types.ProjectTRE) uuid.UUID { return p.ID }) ||
		!sameLinkedProjects(existing.ProjectsDSH, linkableProjects.DSH, func(p types.ProjectDSH) uuid.UUID { return p.ID })
	if err := tx.Model(&existing).Omit("ProjectsTRE.*").Association("ProjectsTRE").Replace(linkableProjects.TRE); err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(err, "failed to update linked TRE projects")
	}
	if err := tx.Model(&existing).Omit("ProjectsDSH.*").Association("ProjectsDSH").Replace(linkableProjects.DSH); err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(err, "failed to update linked DSH projects")
	}
	if linksChanged {
		if err := audit.LogProjectSensitiveRedcapLinks(tx, updater, existing.Project, linkableProjects.TRE, linkableProjects.DSH); err != nil {
			tx.Rollback()
			return err
		}
	}
	if err := tx.Model(&existing).Update("description", data.Description).Error; err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(err, "failed to update REDCap tier 3 project")
	}
	return types.NewErrFromGorm(tx.Commit().Error, "failed to commit create project transaction")
}

// Minimum wait after a failed REDCap deployment before another attempt
const redcapDeployCooldown = 30 * time.Second

// DeployProjectSensitiveRedcapInRedcap deploys the project in REDCap within the request.
//
// The project row stays locked in a transaction during the REDCap call, so concurrent requests can't create it
// twice and an interrupted deployment rolls back to incomplete. A rollback can't undo the REDCap side: if the
// process dies after REDCap created the project, a retry creates a duplicate there.
func (s *Service) DeployProjectSensitiveRedcapInRedcap(ctx context.Context, user types.User, projectId uuid.UUID) (*types.ProjectSensitiveRedcap, error) {
	project, err := s.ProjectSensitiveRedcapById(projectId)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	if project.DeployFailedAt != nil {
		if wait := redcapDeployCooldown - now.Sub(*project.DeployFailedAt); wait > 0 {
			return nil, types.NewErrClientInvalidObjectF(
				"REDCap deployment failed recently, please wait %d seconds before trying again", int(math.Ceil(wait.Seconds())),
			)
		}
	}

	tx := s.db.Begin()
	defer graceful.RollbackTransactionOnPanic(tx)
	if err := tx.Error; err != nil {
		return nil, types.NewErrFromGorm(err, "failed to begin REDCap deployment transaction")
	}
	// Skip a locked row rather than queueing behind another deployment
	lock := tx.Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate, Options: clause.LockingOptionsSkipLocked}).
		Where("id = ? AND status = ?", project.ID, types.ProjectSensitiveRedcapStatusIncomplete).
		Where("deploy_failed_at IS NULL OR deploy_failed_at <= ?", now.Add(-redcapDeployCooldown)).
		Find(&types.ProjectSensitiveRedcap{})
	if lock.Error != nil {
		tx.Rollback()
		return nil, types.NewErrFromGorm(lock.Error, "failed to lock project for REDCap deployment")
	} else if lock.RowsAffected == 0 {
		tx.Rollback()
		return nil, types.NewErrInvalidObjectF("project must be incomplete, not already being deployed and not cooling down to be deployed in REDCap")
	}

	// Don't let a client disconnect abort an in-flight deployment, which would make its outcome unknown
	redcapProjectID, err := s.redcap.CreateProject(context.WithoutCancel(ctx), redcap.ProjectSpec{
		Title:           project.Project.Name,
		PortalProjectID: project.ProjectID,
	})
	if err != nil {
		// Record the failure before releasing the lock, so that the cooldown applies to any waiting request
		deployErr := recordRedcapDeployFailure(tx, project, err)
		if err := tx.Commit().Error; err != nil {
			log.Err(err).Str("projectId", project.ProjectID.String()).Msg("Failed to commit REDCap deployment failure")
		}
		return nil, deployErr
	}

	if err := recordRedcapDeploySuccess(tx, user, project, redcapProjectID); err != nil {
		// The project exists in REDCap but could not be recorded
		tx.Rollback()
		return nil, recordRedcapDeployFailure(s.db, project, fmt.Errorf(
			"%w: created REDCap project %d but failed to record it: %v", redcap.ErrOutcomeUnknown, redcapProjectID, err,
		))
	}
	return s.ProjectSensitiveRedcapById(projectId)
}

// recordRedcapDeploySuccess marks the project as deployed and commits the transaction
func recordRedcapDeploySuccess(tx *gorm.DB, user types.User, project *types.ProjectSensitiveRedcap, redcapProjectID int) error {
	update := tx.Model(&types.ProjectSensitiveRedcap{}).
		Where("id = ?", project.ID).
		Updates(map[string]any{
			"status":            types.ProjectSensitiveRedcapStatusDeployed,
			"redcap_project_id": redcapProjectID,
			"deploy_failed_at":  nil,
		})
	if update.Error != nil {
		return types.NewErrFromGorm(update.Error, "failed to record REDCap project")
	}
	if err := audit.LogProjectSensitiveRedcapDeployedInRedcap(tx, user, project.Project, redcapProjectID); err != nil {
		return err
	}
	return types.NewErrFromGorm(tx.Commit().Error, "failed to commit REDCap project deployment")
}

// recordRedcapDeployFailure stores why a deployment failed and returns the error for the client.
// The project is still incomplete, so it can be retried after the cooldown
func recordRedcapDeployFailure(db *gorm.DB, project *types.ProjectSensitiveRedcap, deployErr error) error {
	log.Warn().Err(deployErr).
		Str("projectId", project.ProjectID.String()).
		Str("projectName", project.Project.Name).
		Msg("Failed to deploy project in REDCap")

	update := db.Model(&types.ProjectSensitiveRedcap{}).
		Where("id = ? AND status = ?", project.ID, types.ProjectSensitiveRedcapStatusIncomplete).
		Updates(map[string]any{"deploy_failed_at": time.Now()})
	if update.Error != nil {
		log.Err(update.Error).Str("projectId", project.ProjectID.String()).Msg("Failed to record REDCap deployment failure")
	}
	return types.NewErrServerErrorF("failed to deploy REDCap project")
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
		if err := tx.Preload("Project").Where("project_id IN ?", treIDs).Find(&projects.TRE).Error; err != nil {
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
		if err := tx.Preload("Project").Where("project_id IN ?", dshIDs).Find(&projects.DSH).Error; err != nil {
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

// sameLinkedProjects reports whether two sets of linked projects hold the same projects, in any order
func sameLinkedProjects[T any](a, b []T, id func(T) uuid.UUID) bool {
	if len(a) != len(b) {
		return false
	}
	ids := make(map[uuid.UUID]struct{}, len(a))
	for _, p := range a {
		ids[id(p)] = struct{}{}
	}
	for _, p := range b {
		if _, ok := ids[id(p)]; !ok {
			return false
		}
	}
	return true
}
