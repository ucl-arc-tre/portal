package projects

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"github.com/ucl-arc-tre/portal/internal/config"
	"github.com/ucl-arc-tre/portal/internal/graceful"
	treopenapi "github.com/ucl-arc-tre/portal/internal/openapi/tre"
	openapi "github.com/ucl-arc-tre/portal/internal/openapi/web"
	"github.com/ucl-arc-tre/portal/internal/rbac"
	"github.com/ucl-arc-tre/portal/internal/service/audit"
	"github.com/ucl-arc-tre/portal/internal/service/environments"
	"github.com/ucl-arc-tre/portal/internal/types"
	"github.com/ucl-arc-tre/portal/internal/validation"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	storageThresholdRequiringApproval = types.GB(100)
)

func (s *Service) validateProjectTREBase(data openapi.ProjectTREBase) error {
	if data.RequestedStorageGb != nil && *data.RequestedStorageGb < 1 {
		return types.NewErrClientInvalidObjectF("requested storage must be at least 1 GB")
	}
	if data.NumRequiredEgressApprovals < 1 {
		return types.NewErrClientInvalidObjectF("cannot have fewer than 1 egress approver for a project")
	}
	for _, ip := range data.AirlockOutboundWhitelist {
		if !validation.IsIPv4OrFQDN(ip) {
			return types.NewErrClientInvalidObjectF("airlock outbound whitelist must contain only IPs or FQDNs")
		}
	}
	for _, ip := range data.AirlockSshWhitelist {
		if !validation.IsIPv4(ip) {
			return types.NewErrClientInvalidObjectF("airlock SSH whitelist must contain only IPs")
		}
	}
	return nil
}

func (s *Service) validateProjectTREData(data openapi.ProjectTRERequest, studyUUID uuid.UUID) error {
	if !validation.TREProjectNamePattern.MatchString(data.Name) {
		return types.NewErrClientInvalidObjectF("Project name must be 4-14 characters long and contain only lowercase letters and numbers")
	}

	if err := s.validateProjectTREBase(data.Base()); err != nil {
		return err
	}

	if err := s.validateProjectNameUniqueness(data.Name); err != nil {
		return err
	}
	return s.validateProjectTREAssetsAndMembers(data.AssetIds, data.Members, studyUUID)
}

func (s *Service) validateProjectTREUpdate(data openapi.ProjectTREUpdate, projectTre *types.ProjectTRE) error {
	if err := s.validateProjectTREBase(data); err != nil {
		return err
	}

	isIncomplete := projectTre.Status == types.ProjectTREStatusIncomplete
	isDeployed := projectTre.Status == types.ProjectTREStatusDeployed
	if !isIncomplete && !isDeployed {
		return types.NewErrInvalidObjectF("cannot update tre project with [%v] status", projectTre.Status)
	}

	if projectTre.ExternalEncryptionEnabled && !data.ExternalEncryptionEnabled {
		return types.NewErrClientInvalidObjectF("cannot toggle external encryption off once enabled")
	}

	return s.validateProjectTREAssetsAndMembers(data.AssetIds, data.Members, projectTre.Project.StudyID)
}

func (s *Service) validateProjectTREAssetsAndMembers(assetIds []string, members []openapi.ProjectTREMember, studyUUID uuid.UUID) error {
	// Validate assets belong to study and are compatible with TRE environment tier
	if len(assetIds) > 0 {
		environment, err := s.environments.TRE()
		if err != nil {
			return err
		}
		if err := s.validateAssets(assetIds, studyUUID, environment.Tier); err != nil {
			return err
		}
	}

	if err := s.validateProjectMembers(members); err != nil {
		return err
	}

	validUids := []int{}
	for _, member := range members {
		if member.Uid == nil {
			continue
		}
		if *member.Uid < validation.ProjectTREMinValidUid {
			return types.NewErrClientInvalidObjectF("UID was below the allowed minimum")
		} else if slices.Contains(validUids, *member.Uid) {
			return types.NewErrClientInvalidObjectF("UID [%d] was not unique", *member.Uid)
		}
		validUids = append(validUids, *member.Uid)
	}

	return nil
}

func (s *Service) validateProjectNameUniqueness(projectName string) error {
	maxExpectedProjects := 0 // only one project with a given name should exist

	// Check if project name already exists
	var count int64
	err := s.db.Model(&types.Project{}).Where("LOWER(name) = LOWER(?)", projectName).Count(&count).Error
	if err != nil {
		return types.NewErrFromGorm(err, "failed to check for duplicate project name")
	}

	if count > int64(maxExpectedProjects) {
		return types.NewErrClientInvalidObjectF("A project with the name [%v] already exists", projectName)
	}

	return nil
}

func isValidProjectTRERole(role openapi.ProjectTRERoleName) bool {
	for _, validRole := range types.AllProjectTRERoles {
		if string(validRole) == string(role) {
			return true
		}
	}
	return false
}

func (s *Service) validateProjectMembers(members []openapi.ProjectTREMember) error {
	if len(members) == 0 {
		return nil
	}

	errorMessage := ""
	for _, member := range members {
		if len(member.Roles) == 0 {
			errorMessage += fmt.Sprintf("• User '%s' must have at least one role assigned\n\n", member.User.Username)
			continue
		}

		user, err := s.users.UserByUsername(types.Username(member.User.Username))
		if err != nil {
			if errors.Is(err, types.ErrNotFound) {
				errorMessage += fmt.Sprintf("• User '%s' not found. They must become an approved researcher before being added to a project\n\n", member.User.Username)
				continue
			}
			return err
		}

		isApprovedResearcher, err := rbac.HasRole(*user, rbac.ApprovedResearcher)
		if err != nil {
			return err
		}
		if !isApprovedResearcher {
			errorMessage += fmt.Sprintf("• User '%s' does not have the approved researcher role\n\n", member.User.Username)
		}

		for _, role := range member.Roles {
			if !isValidProjectTRERole(role) {
				errorMessage += fmt.Sprintf("• User '%s' has invalid role '%s'\n\n", member.User.Username, role)
			}
		}
	}
	if errorMessage != "" {
		return types.NewErrClientInvalidObjectF("invalid project members:\n\n%s", errorMessage)
	}
	return nil
}

func (s *Service) validateAssets(assetIDs []string, studyUUID uuid.UUID, environmentTier int) error {
	for _, assetIDStr := range assetIDs {
		assetUUID, err := uuid.Parse(assetIDStr)
		if err != nil {
			return types.NewErrClientInvalidObjectF("Invalid asset ID format: %v", assetIDStr)
		}

		var asset types.Asset
		err = s.db.Where("id = ?", assetUUID).First(&asset).Error
		if err != nil {
			if err == gorm.ErrRecordNotFound {
				return types.NewErrClientInvalidObjectF("Asset with ID [%v] does not exist", assetUUID)
			}
			return types.NewErrFromGorm(err, "failed to fetch asset")
		}

		if asset.StudyID != studyUUID {
			return types.NewErrClientInvalidObjectF("Asset [%v] does not belong to the specified study", asset.Title)
		}

		if asset.Tier > environmentTier {
			return types.NewErrClientInvalidObjectF("Asset [%v] has tier %d which is incompatible with environment (max tier %d)", asset.Title, asset.Tier, environmentTier)
		}
	}

	return nil
}

func (s *Service) CreateProjectTRE(ctx context.Context, creator types.User, studyUUID uuid.UUID, data openapi.ProjectTRERequest) error {
	if err := s.validateProjectTREData(data, studyUUID); err != nil {
		return err
	}

	// Get TRE environment
	var treEnvironment types.Environment
	err := s.db.Where("name = ?", environments.TRE).First(&treEnvironment).Error
	if err != nil {
		return types.NewErrFromGorm(err, "failed to fetch TRE environment")
	}

	// Start a transaction
	tx := s.db.Begin()
	defer graceful.RollbackTransactionOnPanic(tx)

	// Create Project record
	project := types.Project{
		Name:          data.Name,
		CreatorUserID: creator.ID,
		StudyID:       studyUUID,
		EnvironmentID: treEnvironment.ID,
	}

	if err := tx.Create(&project).Error; err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(err, "failed to create project")
	}
	var requestedStorageGb *types.GB
	if data.RequestedStorageGb != nil {
		requestedStorageGb = new(types.GB(*data.RequestedStorageGb))
	}

	// Create ProjectTRE record
	projectTRE := types.ProjectTRE{
		ProjectID:                     project.ID,
		EgressNumberRequiredApprovals: data.NumRequiredEgressApprovals,
		ExternalEncryptionEnabled:     data.ExternalEncryptionEnabled,
		AirlockSSHEnabled:             true, // Enable airlock ssh by default
		AirlockWhitelist:              data.AirlockOutboundWhitelist,
		AirlockSSHWhitelist:           data.AirlockSshWhitelist,
		Status:                        types.ProjectTREStatusIncomplete,
		Platform:                      types.ProjectTREPlatformAWS,
		Project:                       project,
		RequestedStorageGB:            requestedStorageGb,
	}

	if err := tx.Create(&projectTRE).Error; err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(err, "failed to create project TRE")
	}

	if err := audit.LogProjectCreation(tx, creator, project); err != nil {
		tx.Rollback()
		return err
	}

	if err := s.createOrUpdateProjectAssets(tx, project.ID, data); err != nil {
		tx.Rollback()
		return err
	}

	// Create ProjectTRERoleBinding records for each member+role
	if err := s.createOrUpdateProjectTRERoleBindings(tx, creator, &projectTRE, data.Members); err != nil {
		tx.Rollback()
		return err
	}

	if err := s.createOrUpdateProjectTREUserConfigs(tx, projectTRE, data.Members); err != nil {
		tx.Rollback()
		return err
	}

	if _, err := rbac.AddProjectTreOwnerRole(studyUUID, project.ID); err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return types.NewErrFromGorm(err, "failed to commit create project transaction")
	}

	return nil
}

func (s *Service) RecordProjectAccessReviewSignoff(id uuid.UUID, signer types.User) error {
	tx := s.db.Begin()
	defer graceful.RollbackTransactionOnPanic(tx)

	var project types.Project
	db := tx.Model(&project).Clauses(clause.Returning{}).Where("id = ?", id).Update("last_access_review", time.Now())
	if err := db.Error; err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(err, "failed to record project access review signoff")
	} else if db.RowsAffected == 0 {
		tx.Rollback()
		return types.NewNotFoundError("project not found")
	}

	if err := audit.LogProjectAccessReviewSignoff(tx, signer, project); err != nil {
		tx.Rollback()
		return err
	}

	return types.NewErrFromGorm(tx.Commit().Error, "failed to commit project access review signoff transaction")
}

// retrieves projects by their IDs
func (s *Service) ProjectsById(projectIds ...uuid.UUID) ([]GenericProject, error) {
	if len(projectIds) == 0 {
		return []GenericProject{}, nil
	}

	var projects []GenericProject
	err := s.genericProjectsQuery().
		Where("projects.id IN ? AND projects.deleted_at IS NULL", projectIds).
		Scan(&projects).Error
	return projects, types.NewErrFromGorm(err, "failed to retrieve projects")
}

// retrieves all projects (for admins and TRE/DSH ops staff), optionally filtered by search query params
func (s *Service) Projects(query QueryParams, envs []types.EnvironmentName, ids ...uuid.UUID) ([]GenericProject, error) {
	projects := []GenericProject{}
	if len(envs) == 0 && len(ids) == 0 {
		return projects, nil
	}
	db := s.genericProjectsQuery().
		Where("projects.deleted_at IS NULL")
	if len(envs) > 0 && len(ids) > 0 {
		db = db.Where("environments.name IN ? OR projects.id IN ?", envs, ids)
	} else if len(envs) > 0 {
		db = db.Where("environments.name IN ?", envs)
	} else if len(ids) > 0 {
		db = db.Where("projects.id IN ?", ids)
	}
	if query.FuzzyName != nil && *query.FuzzyName != "" {
		nameLike := "%" + *query.FuzzyName + "%"
		db = db.Where("projects.name % ? OR projects.name ILIKE ?", *query.FuzzyName, nameLike)
	}
	if query.Owner != nil && *query.Owner != "" {
		ownerLike := "%" + *query.Owner + "%"
		db = db.Joins("LEFT JOIN user_attributes ON user_attributes.user_id = users.id").
			Where("users.username = ? OR user_attributes.chosen_name % ? OR user_attributes.chosen_name ILIKE ? OR user_attributes.email % ? OR user_attributes.email ILIKE ?",
				*query.Owner, *query.Owner, ownerLike, *query.Owner, ownerLike)
	}
	if query.Limit > 0 {
		db = db.Limit(query.Limit)
	}
	db = db.Offset(query.Offset)
	err := db.Scan(&projects).Error
	return projects, types.NewErrFromGorm(err, "failed to retrieve all projects")
}

func (s *Service) genericProjectsQuery() *gorm.DB {
	return s.db.Table("projects").
		Order("projects.created_at DESC").
		Select(`
			projects.id,
	  		projects.study_id,
			projects.name,
			projects.created_at,
			projects.updated_at,
			projects.last_access_review,
			users.username as creator_username,
			environments.name as environment_name,
			COALESCE(pt.status, pd.status, '') as status
		`).Joins("join users on users.id = projects.creator_user_id").
		Joins("join environments on environments.id = projects.environment_id").
		Joins("left join project_tres pt on pt.project_id = projects.id").
		Joins("left join project_dshes pd on pd.project_id = projects.id")
}

// liveProjectTREs restricts a project_tres query to live TRE projects. It is an
// allowlist: the portal project is not soft-deleted, it belongs to the TRE
// environment, and the TRE status is pending-creation, deployed or
// pending-deletion.
func liveProjectTREs(db *gorm.DB) *gorm.DB {
	return db.
		Joins("join projects on projects.id = project_tres.project_id").
		Joins("join environments on environments.id = projects.environment_id").
		Where("environments.name = ?", environments.TRE).
		Where("projects.deleted_at IS NULL").
		Where("project_tres.status IN ?", []types.ProjectTREStatus{
			types.ProjectTREStatusPendingCreation,
			types.ProjectTREStatusDeployed,
			types.ProjectTREStatusPendingDeletion,
		})
}

// Retrieve all active TRE projects together with role bindings and members.
// Only projects with pending creation, deployed, or pending deletion status
// are returned.
func (s *Service) AllProjectTREs() ([]types.ProjectTRE, error) {
	var projectTREs []types.ProjectTRE
	err := s.db.
		Preload("Project").
		Preload("TRERoleBindings.User").
		Preload("Project.Study.Owner").
		Preload("Project.Study.StudyAdmins.User").
		Preload("UserConfigs.User").
		Preload("UserConfigs.DesktopImage").
		Scopes(liveProjectTREs).
		Find(&projectTREs).Error

	return projectTREs, types.NewErrFromGorm(err, "failed to retrieve project TREs")
}

// retrieves a single TRE project by ID with all related data
func (s *Service) ProjectTreById(projectId uuid.UUID) (*types.ProjectTRE, error) {
	var projectTRE types.ProjectTRE
	err := s.db.
		Preload("Project.CreatorUser").
		Preload("Project.Environment").
		Preload("Project.Study").
		Preload("Project.Study.Owner").
		Preload("Project.ProjectAssets.Asset").
		Preload("TRERoleBindings.User").
		Preload("UserConfigs.User").
		Where("project_id = ?", projectId).
		First(&projectTRE).Error

	return &projectTRE, types.NewErrFromGorm(err, "failed to retrieve project TRE data")
}

func (s *Service) SubmitProjectTre(projectId uuid.UUID) error {
	result := s.db.Model(&types.ProjectTRE{}).
		Where("project_id = ?", projectId).
		Where("status = ?", types.ProjectTREStatusIncomplete).
		Update("status", types.ProjectTREStatusPendingApproval)

	if result.Error != nil {
		return types.NewErrFromGorm(result.Error, "failed to submit project")
	}

	if result.RowsAffected == 0 {
		return types.NewErrInvalidObjectF("project must be in Incomplete status to be submitted")
	}

	if project, err := s.ProjectTreById(projectId); err != nil {
		log.Err(err).Msg("Failed to get TRE project")
	} else {
		if err := s.notifyProjectTRERequiresApproval(project); err != nil {
			log.Err(err).Msg("Failed to notify project requires approval")
		}
	}

	return nil
}

// Requests deletion of a Deployed project, transitioning it to Pending Deletion while the TRE team tears down the live environment
func (s *Service) RequestProjectTREDeletion(projectId uuid.UUID) error {
	if err := s.validateProjectAssetsForDeletion(projectId); err != nil {
		return err
	}

	result := s.db.Model(&types.ProjectTRE{}).
		Where("project_id = ?", projectId).
		Where("status = ?", types.ProjectTREStatusDeployed).
		Update("status", types.ProjectTREStatusPendingDeletion)

	if result.Error != nil {
		return types.NewErrFromGorm(result.Error, "failed to request project deletion")
	}

	if result.RowsAffected == 0 {
		return types.NewErrInvalidObjectF("project must be in Deployed status to request deletion")
	}

	return nil
}

// Must match the "arc_tre" location value in web/src/components/ui/storageDefinitions.ts.
const arcTreAssetLocation = "arc_tre"

func (s *Service) validateProjectAssetsForDeletion(projectId uuid.UUID) error {
	var projectAssets []types.ProjectAsset
	err := s.db.Preload("Asset.Locations").Where("project_id = ?", projectId).Find(&projectAssets).Error
	if err != nil {
		return types.NewErrFromGorm(err, "failed to load project assets")
	}

	now := time.Now()
	errorMessage := ""
	for _, projectAsset := range projectAssets {
		asset := projectAsset.Asset

		// A destroyed asset can never block deletion, regardless of its expiry or locations.
		if asset.Status == types.AssetStatusDestroyed {
			continue
		}

		isInArcTre := slices.ContainsFunc(asset.Locations, func(location types.AssetLocation) bool {
			return location.Location == arcTreAssetLocation
		})
		if isInArcTre {
			errorMessage += fmt.Sprintf("• Asset '%s' is still stored in the ARC TRE\n\n", asset.Title)
		}

		if asset.ExpiresAt != nil && asset.ExpiresAt.After(now) {
			errorMessage += fmt.Sprintf("• Asset '%s' has retention until %s\n\n", asset.Title, asset.ExpiresAt.Format(config.DateFormat))
		}
	}
	if errorMessage != "" {
		return types.NewErrClientInvalidObjectF("cannot request deletion: %s", errorMessage)
	}
	return nil
}

func (s *Service) ApproveProject(projectId uuid.UUID, approver types.User) error {
	projectTRE, err := s.ProjectTreById(projectId)
	if err != nil {
		return err
	}
	if projectTRE.Project.CreatorUserID == approver.ID {
		return types.NewErrClientInvalidObject("cannot approve a project you own")
	}

	tx := s.db.Begin()
	defer graceful.RollbackTransactionOnPanic(tx)

	var newStatus types.ProjectTREStatus
	if projectTRE.DeployedVersionUpdatedAt == nil {
		newStatus = types.ProjectTREStatusPendingCreation
	} else {
		newStatus = types.ProjectTREStatusDeployed // pending update
	}

	result := tx.Model(&types.ProjectTRE{}).
		Where("project_id = ?", projectId).
		Where("status = ?", types.ProjectTREStatusPendingApproval).
		Update("status", newStatus)
	if result.Error != nil {
		tx.Rollback()
		return types.NewErrFromGorm(result.Error, "failed to approve project")
	}
	if result.RowsAffected == 0 {
		tx.Rollback()
		return types.NewErrInvalidObjectF("project must be in pending approval status to be approved")
	}

	// initialise the access review timestamp
	if newStatus == types.ProjectTREStatusPendingCreation {
		if err := tx.Model(&types.Project{}).Where("id = ?", projectId).Update("last_access_review", time.Now()).Error; err != nil {
			tx.Rollback()
			return types.NewErrFromGorm(err, "failed to initialise project access review timestamp")
		}
	}

	if err := audit.LogProjectTREApproval(tx, approver, projectTRE.Project); err != nil {
		tx.Rollback()
		return err
	}

	return types.NewErrFromGorm(tx.Commit().Error, "failed to commit project approval transaction")
}

func (s *Service) createOrUpdateProjectAssets(tx *gorm.DB, projectUUID uuid.UUID, project openapi.ProjectWithAssets) error {
	requestedAssetIDs, err := project.AssetUUIDs()
	if err != nil {
		return err
	}

	// Get all existing project assets (including soft-deleted)
	existingProjectAssets := []types.ProjectAsset{}
	if err := tx.Unscoped().Where("project_id = ?", projectUUID).Find(&existingProjectAssets).Error; err != nil {
		return types.NewErrFromGorm(err, "failed to list project assets")
	}

	requestedAssets := []types.ProjectAsset{}
	for _, assetId := range requestedAssetIDs {
		requestedAssets = append(requestedAssets, types.ProjectAsset{
			ProjectID: projectUUID,
			AssetID:   assetId,
		})
	}

	return graceful.UpdateManyExisting(tx, existingProjectAssets, requestedAssets)
}

func (s *Service) createOrUpdateProjectTRERoleBindings(tx *gorm.DB, updater types.User, projectTRE *types.ProjectTRE, members []openapi.ProjectTREMember) error {
	// Get all existing role bindings (including soft-deleted)
	existingBindings := []types.ProjectTRERoleBinding{}
	if err := tx.Unscoped().Where("project_tre_id = ?", projectTRE.ID).Find(&existingBindings).Error; err != nil {
		return types.NewErrFromGorm(err, "failed to list role bindings")
	}

	userIds, err := s.users.UserIds(treProjectMemberUsernames(members)...)
	if err != nil {
		return err
	}

	requestedBindings := []types.ProjectTRERoleBinding{}
	for _, member := range members {
		userId := userIds[types.Username(member.User.Username)]
		for _, role := range member.Roles {
			roleBinding := types.ProjectTRERoleBinding{
				ProjectTREID: projectTRE.ID,
				UserID:       userId,
				Role:         types.ProjectTRERoleName(role),
				User: types.User{
					Model:    types.Model{ID: userId},
					Username: types.Username(member.User.Username),
				},
			}
			requestedBindings = append(requestedBindings, roleBinding)
		}
	}

	if err := audit.LogProjectTREMemberAssignment(tx, updater, requestedBindings, projectTRE.Project); err != nil {
		tx.Rollback()
		return err
	}

	return graceful.UpdateManyExisting(tx, existingBindings, requestedBindings)
}

func (s *Service) createOrUpdateProjectTREUserConfigs(tx *gorm.DB, projectTRE types.ProjectTRE, members []openapi.ProjectTREMember) error {
	existing := []types.ProjectTREUserConfig{}
	if err := tx.Unscoped().Preload("User").Preload("DesktopImage").Where("project_tre_id = ?", projectTRE.ID).Find(&existing).Error; err != nil {
		return types.NewErrFromGorm(err, "failed to list role bindings")
	}

	userIds, err := s.users.UserIds(treProjectMemberUsernames(members)...)
	if err != nil {
		return err
	}

	unixNames := treProjectUserConfigUnixUsernames(existing)

	requested := []types.ProjectTREUserConfig{}
	for _, member := range members {
		if member.DesktopConfig == nil {
			continue
		}
		if member.Uid != nil {
			return types.NewErrInvalidObject("uid is not settable")
		}
		existingIdx := slices.IndexFunc(existing, func(u types.ProjectTREUserConfig) bool {
			return u.User.Username == types.Username(member.User.Username)
		})
		userConfig := types.ProjectTREUserConfig{
			ProjectTREID:           projectTRE.ID,
			UserID:                 userIds[types.Username(member.User.Username)],
			DesktopHPCInstanceType: member.DesktopConfig.HpcInstanceType,
		}
		if exists := existingIdx >= 0; exists {
			existingConfig := existing[existingIdx]
			userConfig.DesktopRootVolumeSize, err = desktopVolumeSize(existingConfig.DesktopRootVolumeSize, member.DesktopConfig.RootVolumeGb)
			if err != nil {
				return types.NewErrClientInvalidObjectF("desktop root volume: %s", err)
			}
			userConfig.DesktopHomeVolumeSize, err = desktopVolumeSize(existingConfig.DesktopHomeVolumeSize, member.DesktopConfig.HomeVolumeGb)
			if err != nil {
				return types.NewErrClientInvalidObjectF("desktop home volume: %s", err)
			}
			userConfig.UID = existingConfig.UID
			userConfig.UnixUsername = existingConfig.UnixUsername
			userConfig.DesktopImageID = existingConfig.DesktopImageID
		} else { // does not exist
			userConfig.DesktopRootVolumeSize, err = desktopVolumeSize(nil, member.DesktopConfig.RootVolumeGb)
			if err != nil {
				return types.NewErrClientInvalidObjectF("desktop root volume: %s", err)
			}
			userConfig.DesktopHomeVolumeSize, err = desktopVolumeSize(nil, member.DesktopConfig.HomeVolumeGb)
			if err != nil {
				return types.NewErrClientInvalidObjectF("desktop home volume: %s", err)
			}
			userConfig.UID, err = projectTRENextUid(append(existing, requested...))
			if err != nil {
				return err
			}

			unixUsername, err := makeValidUnixUsername(member.User.Username)
			if err != nil {
				return types.NewErrInvalidObject("unable to derive Unix username from email")
			}
			if slices.Contains(unixNames, unixUsername) {
				log.Warn().Any("unixUsername", unixUsername).Msg("Duplicate Unix username, appending UID")
				unixUsername = unixUsername + "_" + strconv.Itoa(userConfig.UID)
			}
			userConfig.UnixUsername = unixUsername
			unixNames = append(unixNames, unixUsername)

			image, err := latestTREDesktopImage(tx, projectTRE.Platform)
			if errors.Is(err, types.ErrNotFound) {
				log.Warn().Any("projectId", projectTRE.ID).Msg("Latest TRE project Desktop image not found")
			} else if err != nil {
				return err
			} else {
				userConfig.DesktopImageID = &image.ID
			}
		}

		requested = append(requested, userConfig)
	}
	for _, userConfig := range requested {
		err := tx.Model(&userConfig).
			Where("project_tre_id = ? AND user_id = ?", projectTRE.ID, userConfig.UserID).
			Assign(types.ProjectTREUserConfig{
				DesktopHPCInstanceType: userConfig.DesktopHPCInstanceType,
				DesktopRootVolumeSize:  userConfig.DesktopRootVolumeSize,
				DesktopHomeVolumeSize:  userConfig.DesktopHomeVolumeSize,
				DesktopImageID:         userConfig.DesktopImageID,
			}).
			Attrs(types.ProjectTREUserConfig{
				UID: userConfig.UID,
			}).
			FirstOrCreate(&userConfig).
			Error
		if err != nil {
			return types.NewErrFromGorm(err, "failed to create/update project tre config")
		}
	}
	for _, userConfig := range existing {
		hasUser := func(u types.ProjectTREUserConfig) bool { return u.User.Username == userConfig.User.Username }
		isDeleted := !slices.ContainsFunc(requested, hasUser)
		if isDeleted {
			if err := tx.Delete(&userConfig).Error; err != nil {
				return types.NewErrFromGorm(err, "failed to delete old user project tre config")
			}
		}
	}
	return nil
}

func latestTREDesktopImage(tx *gorm.DB, platform types.ProjectTREPlatform) (*types.ProjectTREVMImage, error) {
	image := types.ProjectTREVMImage{
		Kind:     types.ProjectTREProjectTREVMImageKindDesktop,
		Platform: platform,
	}
	err := tx.Where(&image).Order("created_at desc").First(&image).Error
	return &image, types.NewErrFromGorm(err, "failed to get latest desktop image")
}

func desktopVolumeSize(existing *types.GB, requested *int) (*types.GB, error) {
	if requested == nil {
		return existing, nil
	}
	if *requested < 0 {
		return nil, types.NewErrInvalidObject("size must not be negative")
	}
	size := types.GB(*requested)
	if existing != nil && size < *existing {
		return nil, types.NewErrClientInvalidObject("volume size cannot be reduced once set")
	}
	return &size, nil
}

func updateRequiresApproval(old *types.ProjectTRE, new openapi.ProjectTREUpdate) bool {
	if new.RequestedStorageGb != nil &&
		old.RequestedStorageGB == nil &&
		types.GB(*new.RequestedStorageGb) > storageThresholdRequiringApproval {
		return true
	}
	if new.RequestedStorageGb != nil &&
		old.RequestedStorageGB != nil &&
		types.GB(*new.RequestedStorageGb) > *old.RequestedStorageGB &&
		types.GB(*new.RequestedStorageGb) > storageThresholdRequiringApproval {
		return true
	}

	for _, member := range new.Members {
		if member.DesktopConfig == nil ||
			member.DesktopConfig.HpcInstanceType == nil ||
			*member.DesktopConfig.HpcInstanceType == "" {
			continue
		}
		hasMatchingHPCDesktop := slices.ContainsFunc(old.UserConfigs, func(config types.ProjectTREUserConfig) bool {
			return config.User.Username == types.Username(member.User.Username) &&
				config.DesktopHPCInstanceType != nil &&
				string(*config.DesktopHPCInstanceType) == *member.DesktopConfig.HpcInstanceType
		})
		if !hasMatchingHPCDesktop {
			return true
		}
	}

	return false
}

func (s *Service) notifyProjectTRERequiresApproval(projectTRE *types.ProjectTRE) error {
	if projectTRE == nil {
		return nil
	}
	treOpsStaff, err := s.users.TreOpsStaff()
	if err != nil {
		return err
	}
	return s.notifications.NotifyProjectTrePendingApproval(projectTRE.Project, treOpsStaff)
}

func (s *Service) UpdateProjectTRE(projectTRE *types.ProjectTRE, data openapi.ProjectTREUpdate, updater types.User) error {
	if err := s.validateProjectTREUpdate(data, projectTRE); err != nil {
		return err
	}

	tx := s.db.Begin()
	defer graceful.RollbackTransactionOnPanic(tx)

	if projectTRE.Status == types.ProjectTREStatusDeployed && updateRequiresApproval(projectTRE, data) {
		projectTRE.Status = types.ProjectTREStatusPendingApproval
	} else if projectTRE.Status != types.ProjectTREStatusDeployed {
		projectTRE.Status = types.ProjectTREStatusIncomplete
	}
	if data.RequestedStorageGb != nil {
		projectTRE.RequestedStorageGB = new(types.GB(*data.RequestedStorageGb))
	}
	projectTRE.EgressNumberRequiredApprovals = data.NumRequiredEgressApprovals
	projectTRE.ExternalEncryptionEnabled = data.ExternalEncryptionEnabled
	projectTRE.AirlockWhitelist = data.AirlockOutboundWhitelist
	projectTRE.AirlockSSHWhitelist = data.AirlockSshWhitelist
	projectTRE.RequestedVersionUpdatedAt = new(time.Now())

	result := tx.Model(&types.ProjectTRE{}).
		Where("id = ?", projectTRE.ID).
		Updates(projectTRE)

	if err := result.Error; err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(result.Error, "failed to update TRE project")
	} else if result.RowsAffected == 0 {
		return types.NewErrInvalidObject("failed to find project TRE to update")
	}

	if err := s.createOrUpdateProjectAssets(tx, projectTRE.ProjectID, data); err != nil {
		tx.Rollback()
		return err
	}

	if err := s.createOrUpdateProjectTRERoleBindings(tx, updater, projectTRE, data.Members); err != nil {
		tx.Rollback()
		return err
	}

	if err := s.createOrUpdateProjectTREUserConfigs(tx, *projectTRE, data.Members); err != nil {
		tx.Rollback()
		return err
	}

	if err := tx.Commit().Error; err != nil {
		return types.NewErrFromGorm(err, "failed to commit update project transaction")
	}

	if projectTRE.Status == types.ProjectTREStatusPendingApproval {
		if err := s.notifyProjectTRERequiresApproval(projectTRE); err != nil {
			log.Err(err).Msg("Failed to notify tre ops of required approval")
		}
	}

	return nil
}

func (s *Service) DeleteProjectTRE(projectId uuid.UUID, deleter types.User) error {
	tx := s.db.Begin()
	defer graceful.RollbackTransactionOnPanic(tx)

	// Retrieve the ProjectTRE
	var projectTRE types.ProjectTRE
	err := tx.Preload("Project").Where("project_id = ?", projectId).First(&projectTRE).Error
	if err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(err, "failed to find project TRE")
	}

	if projectTRE.Status != types.ProjectTREStatusIncomplete && projectTRE.Status != types.ProjectTREStatusPendingApproval {
		tx.Rollback()
		return types.NewErrInvalidObjectF("deletion must have an incomplete or pending approval status. was [%v]", projectTRE.Status)
	}

	// A previously deployed project returns to pending approval when an update is requested,
	// so it still exists in the TRE environment and must not be deleted immediately.
	if projectTRE.DeployedVersionUpdatedAt != nil {
		tx.Rollback()
		return types.NewErrInvalidObjectF("project has been deployed so cannot be deleted immediately")
	}

	// Soft delete all ProjectTRERoleBindings for this project
	err = tx.Where("project_tre_id = ?", projectTRE.ID).Delete(&types.ProjectTRERoleBinding{}).Error
	if err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(err, "failed to delete project TRE role bindings")
	}

	err = tx.Where("project_tre_id = ?", projectTRE.ID).Delete(&types.ProjectTREUserConfig{}).Error
	if err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(err, "failed to delete project TRE user configs")
	}

	// Soft delete all ProjectAssets for this project
	err = tx.Where("project_id = ?", projectId).Delete(&types.ProjectAsset{}).Error
	if err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(err, "failed to delete project assets")
	}

	// Soft delete the ProjectTRE record
	err = tx.Delete(&projectTRE).Error
	if err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(err, "failed to delete project TRE")
	}

	// Soft delete the base Project record
	err = tx.Where("id = ?", projectId).Delete(&types.Project{}).Error
	if err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(err, "failed to delete project")
	}

	if err := audit.LogProjectTREDeleted(tx, deleter, projectTRE.Project); err != nil {
		tx.Rollback()
		return err
	}

	return types.NewErrFromGorm(tx.Commit().Error, "failed to commit delete project transaction")
}

func (s *Service) CreateTREVMImage(data treopenapi.VMImage) error {
	if data.Id == "" || data.Name == "" || data.Description == "" {
		return types.NewErrClientInvalidObjectF("id, name, description are required")
	}
	if !data.Platform.Valid() {
		return types.NewErrClientInvalidObjectF("invalid platform")
	} else if !slices.Contains(types.ProjectTREPlatforms, types.ProjectTREPlatform(data.Platform)) {
		return types.NewErrServerError("mismatch between api and db platform names")
	}
	var kind types.ProjectTREProjectTREVMImageKind
	switch data.Kind {
	case treopenapi.Desktop:
		kind = types.ProjectTREProjectTREVMImageKindDesktop
	case treopenapi.AirlockExternal:
		kind = types.ProjectTREProjectTREVMImageKindAirlockExternal
	case treopenapi.AirlockInternal:
		kind = types.ProjectTREProjectTREVMImageKindAirlockInternal
	default:
		return types.NewErrClientInvalidObjectF("invalid kind")
	}
	platform := types.ProjectTREPlatform(data.Platform)
	image := types.ProjectTREVMImage{}
	result := s.db.Where(types.ProjectTREVMImage{ImageId: data.Id, Platform: platform}).
		Assign(types.ProjectTREVMImage{
			ImageId:     data.Id,
			Name:        data.Name,
			Description: data.Description,
			Platform:    platform,
			Kind:        kind,
		}).
		FirstOrCreate(&image)
	return types.NewErrFromGorm(result.Error, "failed to create TRE project vm image")
}

func (s *Service) UpdateProjectTREDeployed(projectName string, data treopenapi.ProjectUpdate) error {
	if !data.Status.Valid() {
		return types.NewErrClientInvalidObjectF("invalid status")
	}
	status := types.ProjectTREStatus(data.Status)
	if status != types.ProjectTREStatusDeployed && status != types.ProjectTREStatusDeleted {
		return types.NewErrClientInvalidObjectF("status can only be deployed or deleted, was [%s]", status)
	}
	deployedVersionUpdatedAt, err := time.Parse(config.TimeFormat, data.DeployedVersionUpdatedAt)
	if err != nil {
		return types.NewErrClientInvalidObjectF("failed to parse deployed update time: %s", err.Error())
	}

	project := types.Project{}
	result := s.db.Preload("CreatorUser").Where("name = ?", projectName).First(&project)

	if err := result.Error; err != nil {
		return types.NewErrFromGorm(err, "failed to update TRE project: parent project get error")
	}

	projectTRE := types.ProjectTRE{}
	result = s.db.Where("project_id = ?", project.ID).First(&projectTRE)
	if err := result.Error; err != nil {
		return types.NewErrFromGorm(err, "failed to update TRE project: TRE project get error")
	}
	currentStatus := projectTRE.Status
	if status == types.ProjectTREStatusDeployed && currentStatus == types.ProjectTREStatusPendingApproval {
		// If there is an approval pending then we can't update the status to deployed,
		// so leave the approval pending status but update the deployedVersionUpdatedAt
		status = types.ProjectTREStatusPendingApproval
	}

	result = s.db.Model(projectTRE).
		Where("id = ?", projectTRE.ID).
		Updates(types.ProjectTRE{
			Status:                   status,
			DeployedVersionUpdatedAt: &deployedVersionUpdatedAt,
		})
	if err := result.Error; err != nil {
		return types.NewErrFromGorm(err, "failed to update TRE project")
	}

	if currentStatus == types.ProjectTREStatusPendingCreation && status == types.ProjectTREStatusDeployed {
		err := s.notifications.NotifyProjectDeployed(project, project.CreatorUser)
		if err != nil {
			log.Err(err).Msg("Failed to notify project deployed") // not fatal
		}
	}
	return nil
}

func (s *Service) ImportProjectTRE(data openapi.ProjectTREImport) error {
	tre, err := s.environments.TRE()
	if err != nil {
		return err
	}

	tx := s.db.Begin()
	defer graceful.RollbackTransactionOnPanic(tx)

	project := types.Project{}
	findResult := s.db.Where("name = ?", data.Name).Find(&project)
	if err := findResult.Error; err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(err, "failed to find project")
	} else if findResult.RowsAffected == 0 {
		log.Debug().Str("name", data.Name).Msg("Project did not exist yet")

		// NOTE: should use service here, but will be deleted after import so going quick and dirty
		err := s.db.Where("caseref = ?", data.Caseref).First(&project.Study).Error
		if err != nil {
			tx.Rollback()
			return types.NewErrFromGorm(err, "failed to find study")
		}
		project.Name = data.Name
		project.StudyID = project.Study.ID
		project.CreatorUserID = project.Study.OwnerUserID
		project.EnvironmentID = tre.ID

		if err := tx.Create(&project).Error; err != nil {
			tx.Rollback()
			return types.NewErrFromGorm(err, "failed to create project")
		}
	}

	projectTRE := types.ProjectTRE{}
	now := time.Now()
	err = tx.Where("project_id = ?", project.ID).
		Assign(types.ProjectTRE{
			ProjectID:                     project.ID,
			Status:                        types.ProjectTREStatus(data.Status),
			EgressNumberRequiredApprovals: data.NumRequiredEgressApprovals,
			ExternalEncryptionEnabled:     data.ExternalEncryptionEnabled,
			AirlockSSHEnabled:             data.AirlockSshEnabled,
			AirlockWhitelist:              data.AirlockOutboundWhitelist,
			RequestedVersionUpdatedAt:     &now,
			DeployedVersionUpdatedAt:      &now,
			MonthlyBudget:                 data.MonthlyBudget,
			Platform:                      types.ProjectTREPlatform(data.Platform),
		}).
		FirstOrCreate(&projectTRE).Error

	if err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(err, "failed to create tre project")
	}
	log.Debug().Any("projectTRE", projectTRE).Msg("Got TRE project")

	users := map[types.Username]types.User{}
	roleBindings := []types.ProjectTRERoleBinding{}
	for _, member := range data.Members {
		user, err := s.users.PersistedUser(types.Username(member.User.Username))
		if err != nil {
			tx.Rollback()
			return types.NewErrFromGorm(err, "failed to get tre user")
		}
		users[user.Username] = user

		for _, role := range member.Roles {
			roleBindings = append(roleBindings, types.ProjectTRERoleBinding{
				ProjectTREID: projectTRE.ID,
				UserID:       user.ID,
				Role:         types.ProjectTRERoleName(role),
			})
		}
	}
	existingRoleBindings := []types.ProjectTRERoleBinding{}
	if err := tx.Unscoped().Where("project_tre_id = ?", projectTRE.ID).Find(&existingRoleBindings).Error; err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(err, "failed to get ProjectTRERoleBinding")
	}
	if err := graceful.UpdateManyExisting(tx, existingRoleBindings, roleBindings); err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(err, "failed to replace tre project role bindings")
	}

	for _, member := range data.Members {
		user, exists := users[types.Username(member.User.Username)]
		if !exists {
			log.Error().Any("username", member.User.Username).Msg("User did not have any rold bindings - skipping user config")
			continue
		}
		if member.Uid == nil || member.DesktopConfig == nil || member.DesktopConfig.ImageId == nil {
			tx.Rollback()
			return types.NewErrClientInvalidObjectF("member uid and desktop config must be set")
		}
		if *member.DesktopConfig.ImageId == "" {
			tx.Rollback()
			return types.NewErrClientInvalidObjectF("desktop image id must be set")
		}
		image := types.ProjectTREVMImage{
			Name:     fmt.Sprintf("Imported: %s", *member.DesktopConfig.ImageId),
			ImageId:  *member.DesktopConfig.ImageId,
			Kind:     types.ProjectTREProjectTREVMImageKindDesktop,
			Platform: types.ProjectTREPlatform(data.Platform),
		}
		if err := tx.Where(&image).FirstOrCreate(&image).Error; err != nil {
			tx.Rollback()
			return types.NewErrFromGorm(err, "failed to create project TRE image")
		}

		var rootVolumeGb *uint
		if v := member.DesktopConfig.RootVolumeGb; v != nil { // #nosec G115 -- volume gb size wont exceed MaxInt
			rootVolumeGb = new(uint(*v))
		}
		userConfig := types.ProjectTREUserConfig{
			ProjectTREID:           projectTRE.ID,
			UserID:                 user.ID,
			UID:                    *member.Uid,
			DesktopRootVolumeSize:  rootVolumeGb,
			DesktopHPCInstanceType: member.DesktopConfig.HpcInstanceType,
			DesktopImageID:         &image.ID,
		}
		if err := tx.Where(types.ProjectTREUserConfig{ // NOTE: does not clear old associations
			ProjectTREID: projectTRE.ID,
			UserID:       user.ID,
		}).Assign(types.ProjectTREUserConfig{
			UID:                    *member.Uid,
			DesktopRootVolumeSize:  rootVolumeGb,
			DesktopHPCInstanceType: member.DesktopConfig.HpcInstanceType,
			DesktopImageID:         &image.ID,
		}).FirstOrCreate(&userConfig).Error; err != nil {
			tx.Rollback()
			return types.NewErrFromGorm(err, "failed to create ProjectTREUserConfig")
		}
	}

	if _, err := rbac.AddProjectTreOwnerRole(project.StudyID, project.ID); err != nil {
		tx.Rollback()
		return err
	}
	return types.NewErrFromGorm(tx.Commit().Error, "failed to import tre project")
}

func treProjectMemberUsernames(members []openapi.ProjectTREMember) []types.Username {
	usernames := []types.Username{}
	for _, member := range members {
		usernames = append(usernames, types.Username(member.User.Username))
	}
	return usernames
}

func treProjectUserConfigUnixUsernames(configs []types.ProjectTREUserConfig) []string {
	unixUsernames := []string{}
	for _, config := range configs {
		unixUsernames = append(unixUsernames, config.UnixUsername)
	}
	return unixUsernames
}

func projectTRENextUid(userConfigs []types.ProjectTREUserConfig) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()
	uid := validation.ProjectTREMinValidUid
	for {
		select {
		case <-ctx.Done():
			return -1, types.NewErrServerError("failed to find a new tre project uid")
		default:
		}
		if !slices.ContainsFunc(userConfigs, func(u types.ProjectTREUserConfig) bool { return u.UID == uid }) {
			break
		}
		uid++
	}
	return uid, nil
}

// Generates a valid Unix username of max 10 chars from a valid email address.
// Both UCL and non-UCL email addresses are handled identically. The local
// part of an email (i.e. the part before the '@') is used for generating a
// valid Unix username by stripping or replacing invalid characters.
//
// Valid Unix username regex: ^[a-z_]([a-z0-9_-]{0,31}|[a-z0-9_-]{0,30}\$)$
func makeValidUnixUsername(email string) (string, error) {
	local, domain, _ := strings.Cut(email, "@")
	if local == "" || domain == "" {
		return "", errors.New("invalid email")
	}

	local = strings.ToLower(local)
	var b strings.Builder
	for _, r := range local {
		if b.Len() >= maxUnixUsernameLength {
			break
		}
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r)
		case (r >= '0' && r <= '9') || r == '_' || r == '-':
			// Digits and '-' are not allowed as the first character,
			// but '_' is allowed anywhere
			if b.Len() == 0 && r != '_' {
				b.WriteByte('_')
			} else {
				b.WriteRune(r)
			}
		case r == '.' || r == '+':
			// Common email separators map to '_' but not as first char
			// to keep names starting with a letter where possible
			if b.Len() > 0 {
				b.WriteRune('_')
			}
		}
	}

	if b.Len() == 0 {
		return "", errors.New("no valid characters")
	}
	unixUsername := b.String()
	return unixUsername[:min(maxUnixUsernameLength, len(unixUsername))], nil
}
