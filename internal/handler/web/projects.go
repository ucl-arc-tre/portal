package web

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"github.com/ucl-arc-tre/portal/internal/config"
	"github.com/ucl-arc-tre/portal/internal/middleware"
	openapi "github.com/ucl-arc-tre/portal/internal/openapi/web"
	"github.com/ucl-arc-tre/portal/internal/rbac"
	"github.com/ucl-arc-tre/portal/internal/service/environments"
	"github.com/ucl-arc-tre/portal/internal/service/projects"
	"github.com/ucl-arc-tre/portal/internal/types"
)

func (h *Handler) projectsAll(params openapi.GetProjectsParams, envs []types.EnvironmentName, ids ...uuid.UUID) ([]projects.GenericProject, error) {
	if !params.Valid() {
		return []projects.GenericProject{}, types.NewErrClientInvalidObject("invalid query param")
	}
	if params.Limit != nil && *params.Limit > config.MaxPageSize {
		return []projects.GenericProject{}, types.NewErrClientInvalidObjectF("maxItems cannot be greater than %d", config.MaxPageSize)
	}
	if params.Limit != nil && *params.Limit <= 0 {
		return []projects.GenericProject{}, types.NewErrClientInvalidObject("maxItems must be greater than 0")
	}
	if params.Offset != nil && *params.Offset < 0 {
		return []projects.GenericProject{}, types.NewErrClientInvalidObject("startIndex cannot be negative")
	}

	queryParams := projects.QueryParams{
		Owner:  params.Owner,
		Limit:  config.DefaultPageSize,
		Offset: 0,
	}
	if params.QueryIsOwnerUsername() {
		queryParams.Owner = params.Query
	} else if params.Query != nil {
		queryParams.FuzzyName = params.Query
	}
	if params.Limit != nil {
		queryParams.Limit = *params.Limit
	}
	if params.Offset != nil {
		queryParams.Offset = *params.Offset
	}
	return h.projects.Projects(queryParams, envs, ids...)
}

func (h *Handler) GetProjects(ctx *gin.Context, params openapi.GetProjectsParams) {
	user := middleware.GetUser(ctx)

	isDshOpsStaff, err := rbac.HasRole(user, rbac.DSHOpsStaff)
	if err != nil {
		setError(ctx, err, "Failed to check user roles")
		return
	}

	isTreOpsStaff, err := rbac.HasRole(user, rbac.TreOpsStaff)
	if err != nil {
		setError(ctx, err, "Failed to check user roles")
		return
	}

	canSeeAllEnvironments, err := rbac.HasAnyListedRole(user, rbac.Admin, rbac.IGOpsStaff, rbac.IGAdmin)
	if err != nil {
		setError(ctx, err, "Failed to check user roles")
		return
	}
	envs := []types.EnvironmentName{}
	if canSeeAllEnvironments {
		envs = append(envs, environments.DSH, environments.TRE, environments.SensitiveRedCap)
	}
	if isTreOpsStaff && !canSeeAllEnvironments {
		envs = append(envs, environments.TRE)
	}
	if isDshOpsStaff && !canSeeAllEnvironments {
		envs = append(envs, environments.DSH)
	}
	projectIds, err := rbac.ProjectIDsWithRole(user, rbac.ProjectOwner)
	if err != nil {
		setError(ctx, err, "Failed to get project IDs")
		return
	}

	projects, err := h.projectsAll(params, envs, projectIds...)
	if err != nil {
		setError(ctx, err, "Failed to get projects")
		return
	}

	// Convert to OpenAPI format
	response := []openapi.Project{}
	for _, project := range projects {
		response = append(response, openapi.Project{
			Id:               project.ID.String(),
			Name:             project.Name,
			StudyId:          project.StudyId.String(),
			Creator:          h.userDataSummary(project.CreatorUsername),
			CreatedAt:        openapi.FormatTime(project.CreatedAt),
			UpdatedAt:        openapi.FormatTime(project.UpdatedAt),
			EnvironmentName:  openapi.EnvironmentName(project.EnvironmentName),
			Status:           project.Status,
			LastAccessReview: openapi.FormatOptionalTime(project.LastAccessReview),
		})
	}

	ctx.JSON(http.StatusOK, response)
}

func (h *Handler) GetProjectsTre(ctx *gin.Context) {
	// todo: implement fetching tre projects

	ctx.Status(http.StatusNotImplemented)
}

func (h *Handler) PostProjectsTre(ctx *gin.Context) {
	projectTreData := openapi.ProjectTRERequest{}
	if err := bindJSONOrSetError(ctx, &projectTreData); err != nil {
		return
	}

	studyUUID, err := uuid.Parse(projectTreData.StudyId)
	if err != nil {
		setError(ctx, types.NewErrInvalidObject(err), "Invalid study ID")
		return
	}

	user := middleware.GetUser(ctx)
	// Validate that user has owner role on the study
	if isStudyOwner, err := rbac.IsStudyOwner(user, studyUUID); err != nil {
		setError(ctx, err, "Failed to check study access")
		return
	} else if !isStudyOwner {
		ctx.Status(http.StatusForbidden)
		return
	}

	if err := h.projects.CreateProjectTRE(ctx, user, studyUUID, projectTreData); err != nil {
		setError(ctx, err, "Failed to create project")
		return
	}

	ctx.Status(http.StatusCreated)
}

func (h *Handler) GetProjectsTreProjectId(ctx *gin.Context, projectId uuid.UUID) {
	projectTRE, err := h.projects.ProjectTreById(projectId)
	if projectTRE == nil {
		err = types.NewNotFoundError("failed to find project")
	}
	if err != nil {
		setError(ctx, err, "Failed to get tre project")
		return
	}

	// Extract assets from ProjectAssets relationship
	assets := []openapi.Asset{}
	for _, projectAsset := range projectTRE.Project.ProjectAssets {
		assets = append(assets, assetToOpenApiAsset(projectAsset.Asset))
	}
	response := openapi.ProjectTRE{
		RequestedStorageGb:         optionalInt(projectTRE.RequestedStorageGB),
		Id:                         projectTRE.Project.ID.String(),
		Name:                       projectTRE.Project.Name,
		StudyId:                    projectTRE.Project.StudyID.String(),
		StudyTitle:                 projectTRE.Project.Study.Title,
		Creator:                    h.userDataSummary(projectTRE.Project.CreatorUser.Username),
		CreatedAt:                  openapi.FormatTime(projectTRE.Project.CreatedAt),
		UpdatedAt:                  openapi.FormatTime(projectTRE.Project.UpdatedAt),
		EnvironmentName:            openapi.EnvironmentName(projectTRE.Project.Environment.Name),
		NumRequiredEgressApprovals: projectTRE.EgressNumberRequiredApprovals,
		ExternalEncryptionEnabled:  projectTRE.ExternalEncryptionEnabled,
		AirlockOutboundWhitelist:   projectTRE.AirlockWhitelist,
		AirlockSshWhitelist:        projectTRE.AirlockSSHWhitelist,
		Status:                     openapi.ProjectTREStatus(projectTRE.Status),
		Assets:                     assets,
		Members:                    h.extractProjectMembers(projectTRE),
		AssetIds:                   nil,
		LastAccessReview:           openapi.FormatOptionalTime(projectTRE.Project.LastAccessReview),
		DeployedVersionUpdatedAt:   openapi.FormatOptionalTime(projectTRE.DeployedVersionUpdatedAt),
		StudyOwner:                 h.optionalStudyOwnerSummary(&projectTRE.Project.Study),
	}
	if projectTRE.DeployedVersionUpdatedAt != nil &&
		projectTRE.RequestedVersionUpdatedAt != nil &&
		projectTRE.RequestedVersionUpdatedAt.After(*projectTRE.DeployedVersionUpdatedAt) {
		response.IsPendingDeploymentUpdate = true
	}

	ctx.JSON(http.StatusOK, response)
}

func (h *Handler) PutProjectsTreProjectId(ctx *gin.Context, projectId uuid.UUID) {
	projectUpdateData := openapi.ProjectTREUpdate{}
	if err := bindJSONOrSetError(ctx, &projectUpdateData); err != nil {
		return
	}

	projectTRE, err := h.projects.ProjectTreById(projectId)
	if err != nil {
		setError(ctx, err, "Failed to get project")
		return
	}

	if err := h.projects.UpdateProjectTRE(projectTRE, projectUpdateData, middleware.GetUser(ctx)); err != nil {
		setError(ctx, err, "Failed to update project")
		return
	}

	ctx.Status(http.StatusOK)
}

func (h *Handler) DeleteProjectsTreProjectId(ctx *gin.Context, projectId uuid.UUID) {
	err := h.projects.DeleteProjectTRE(projectId, middleware.GetUser(ctx))
	if err != nil {
		setError(ctx, err, "Failed to delete project")
		return
	}

	ctx.Status(http.StatusNoContent)
}

func (h *Handler) extractProjectMembers(projectTRE *types.ProjectTRE) []openapi.ProjectTREMember {
	rolesMap := map[types.Username][]openapi.ProjectTRERoleName{}

	for _, binding := range projectTRE.TRERoleBindings {
		rolesMap[binding.User.Username] = append(rolesMap[binding.User.Username], openapi.ProjectTRERoleName(binding.Role))
	}

	members := []openapi.ProjectTREMember{}
	for username, roles := range rolesMap {
		members = append(members, openapi.ProjectTREMember{
			User:  h.userDataSummary(username),
			Roles: roles,
		})
	}
	for i, member := range members {
		for _, userConfig := range projectTRE.UserConfigs {
			if userConfig.User.Username == types.Username(member.User.Username) {
				members[i].DesktopConfig = &openapi.ProjectTREUserDesktopConfig{
					HpcInstanceType: userConfig.DesktopHPCInstanceType,
					RootVolumeGb:    optionalInt(userConfig.DesktopRootVolumeSize),
					HomeVolumeGb:    optionalInt(userConfig.DesktopHomeVolumeSize),
				}
			}
		}
	}

	return members
}

func (h *Handler) PostProjectsTreProjectIdAccessReviewSignoff(ctx *gin.Context, projectId uuid.UUID) {
	h.postProjectsProjectIdAccessReviewSignoff(ctx, projectId)
}

func (h *Handler) PatchProjectsTreProjectIdStatus(
	ctx *gin.Context, projectId uuid.UUID, status openapi.PatchProjectsTreProjectIdStatusParamsStatus,
) {
	var err error
	switch status {
	case openapi.PatchProjectsTreProjectIdStatusParamsStatusPending:
		err = h.projects.SubmitProjectTre(projectId)
	case openapi.PatchProjectsTreProjectIdStatusParamsStatusPendingDeletion:
		err = h.projects.RequestProjectTREDeletion(projectId)
	default:
		ctx.Status(http.StatusNotAcceptable)
		return
	}

	if err != nil {
		setError(ctx, err, "Failed to update project status")
		return
	}

	ctx.Status(http.StatusNoContent)
}

func (h *Handler) PostProjectsTreAdminProjectIdApprove(ctx *gin.Context, projectId uuid.UUID) {
	// TODO: check that the project status is "Pending", otherwise return a 400??

	user := middleware.GetUser(ctx)
	err := h.projects.ApproveProject(projectId, user)
	if err != nil {
		setError(ctx, err, "Failed to approve project")
		return
	}

	ctx.Status(http.StatusOK)
}

func (h *Handler) PostProjectsTreAdminImport(ctx *gin.Context) {
	data := openapi.ProjectTREImport{}
	if err := bindJSONOrSetError(ctx, &data); err != nil {
		return
	}

	err := h.projects.ImportProjectTRE(data)
	if err != nil {
		setError(ctx, err, "Failed to import project")
		return
	}
	ctx.Status(http.StatusNoContent)
}

func (h *Handler) GetProjectsDshProjectId(ctx *gin.Context, projectId uuid.UUID) {
	projectDSH, err := h.projects.ProjectDSHById(projectId)
	if err != nil {
		setError(ctx, err, "Failed to get project")
		return
	}

	members := map[types.Username]openapi.ProjectDSHMember{}
	for _, roleBinding := range projectDSH.RoleBindings {
		role := openapi.ProjectDSHRole(roleBinding.Role)
		member, exists := members[roleBinding.User.Username]
		if exists {
			member.Roles = append(members[roleBinding.User.Username].Roles, role)
		} else {
			member.Roles = []openapi.ProjectDSHRole{role}
		}
		members[roleBinding.User.Username] = member
	}

	response := openapi.ProjectDSH{
		Name:             projectDSH.Project.Name,
		Id:               projectId.String(),
		EnvironmentName:  string(environments.DSH),
		StudyId:          projectDSH.Project.Study.ID.String(),
		StudyTitle:       projectDSH.Project.Study.Title,
		Assets:           new([]openapi.Asset{}),
		Status:           openapi.ProjectDSHStatus(projectDSH.Status),
		LastAccessReview: openapi.FormatOptionalTime(projectDSH.Project.LastAccessReview),
		Members:          []openapi.ProjectDSHMember{},
		StudyOwner:       h.optionalStudyOwnerSummary(&projectDSH.Project.Study),
	}
	for username, member := range members {
		response.Members = append(response.Members, openapi.ProjectDSHMember{
			User:  h.userDataSummary(username),
			Roles: member.Roles,
		})
	}
	ctx.JSON(http.StatusOK, response)
}

func (h *Handler) PostProjectsDshProjectIdAccessReviewSignoff(ctx *gin.Context, projectId uuid.UUID) {
	h.postProjectsProjectIdAccessReviewSignoff(ctx, projectId)
}

// Called by an IAO/IAA to confirm access rights for this project have been reviewed, resetting the review timestamp
func (h *Handler) postProjectsProjectIdAccessReviewSignoff(ctx *gin.Context, projectId uuid.UUID) {
	if err := h.projects.RecordProjectAccessReviewSignoff(projectId, middleware.GetUser(ctx)); err != nil {
		setError(ctx, err, "Failed to record project access review signoff")
		return
	}

	ctx.Status(http.StatusOK)
}

func (h *Handler) optionalStudyOwnerSummary(study *types.Study) *openapi.UserDataSummary {
	if study == nil {
		return nil
	}
	return new(h.userDataSummary(study.Owner.Username))
}

func (h *Handler) userDataSummary(username types.Username) openapi.UserDataSummary {
	summary := openapi.UserDataSummary{
		Username: string(username),
	}
	if chosenName, err := h.users.CachedUserChosenName(username); err != nil {
		log.Err(err).Msg("Failed to get cached chosen name")
	} else if chosenName != nil {
		summary.Name = new(string(*chosenName))
	}
	return summary
}

func (h *Handler) GetProjectsSensitiveredcap(ctx *gin.Context) {
	user := middleware.GetUser(ctx)
	canSeeAll, err := rbac.HasAnyListedRole(user, rbac.Admin, rbac.IGOpsStaff, rbac.IGAdmin)
	if err != nil {
		setError(ctx, err, "Failed to check user roles")
		return
	}
	var projects []types.ProjectSensitiveRedcap
	if canSeeAll {
		projects, err = h.projects.AllProjectsSensitiveRedcap()
	} else {
		ids, roleErr := rbac.ProjectIDsWithRole(user, rbac.ProjectOwner)
		if roleErr != nil {
			setError(ctx, roleErr, "Failed to get project IDs")
			return
		}
		projects, err = h.projects.ProjectsSensitiveRedcapByIds(ids...)
	}
	if err != nil {
		setError(ctx, err, "Failed to get projects")
		return
	}
	response := []openapi.ProjectSensitiveREDCap{}
	for _, project := range projects {
		response = append(response, h.sensitiveRedcapToOpenApi(project))
	}
	ctx.JSON(http.StatusOK, response)
}

func (h *Handler) PostProjectsSensitiveredcap(ctx *gin.Context) {
	data := openapi.ProjectSensitiveREDCapRequest{}
	if err := bindJSONOrSetError(ctx, &data); err != nil {
		return
	}
	studyID, err := uuid.Parse(data.StudyId)
	if err != nil {
		setError(ctx, types.NewErrInvalidObject(err), "Invalid study ID")
		return
	}
	user := middleware.GetUser(ctx)
	if owner, err := rbac.IsStudyOwner(user, studyID); err != nil {
		setError(ctx, err, "Failed to check study access")
		return
	} else if !owner {
		ctx.Status(http.StatusForbidden)
		return
	}
	if err := h.projects.CreateProjectSensitiveRedcap(user, studyID, data); err != nil {
		setError(ctx, err, "Failed to create project")
		return
	}
	ctx.Status(http.StatusNoContent)
}

func (h *Handler) GetProjectsSensitiveredcapProjectId(ctx *gin.Context, projectId openapi.ProjectIdParam) {
	project, err := h.projects.ProjectSensitiveRedcapById(projectId)
	if err != nil {
		setError(ctx, err, "Failed to get project")
		return
	}
	ctx.JSON(http.StatusOK, h.sensitiveRedcapToOpenApi(*project))
}

func (h *Handler) PutProjectsSensitiveredcapProjectId(ctx *gin.Context, projectId openapi.ProjectIdParam) {
	data := openapi.ProjectSensitiveREDCapUpdate{}
	if err := bindJSONOrSetError(ctx, &data); err != nil {
		return
	}
	user := middleware.GetUser(ctx)
	err := h.projects.UpdateProjectSensitiveRedcap(user, projectId, data)
	if err != nil {
		setError(ctx, err, "Failed to get project")
		return
	}
	ctx.Status(http.StatusNoContent)
}

func (h *Handler) PatchProjectsSensitiveredcapProjectIdStatus(
	ctx *gin.Context,
	projectId openapi.ProjectIdParam,
	status openapi.PatchProjectsSensitiveredcapProjectIdStatusParamsStatus,
) {
	var err error
	switch status {
	case openapi.PatchProjectsSensitiveredcapProjectIdStatusParamsStatusPendingCreation:
		err = h.projects.SubmitProjectSensitiveRedcap(projectId)
	default:
		ctx.Status(http.StatusNotAcceptable)
		return
	}

	if err != nil {
		setError(ctx, err, "Failed to update project status")
		return
	}
	ctx.Status(http.StatusNoContent)
}

func (h *Handler) sensitiveRedcapToOpenApi(project types.ProjectSensitiveRedcap) openapi.ProjectSensitiveREDCap {
	assets := []openapi.Asset{}
	assetIDs := []string{}
	for _, asset := range project.Project.ProjectAssets {
		assets = append(assets, assetToOpenApiAsset(asset.Asset))
		assetIDs = append(assetIDs, asset.AssetID.String())
	}
	treIDs, dshIDs := []string{}, []string{}
	for _, linked := range project.ProjectsTRE {
		treIDs = append(treIDs, linked.ProjectID.String())
	}
	for _, linked := range project.ProjectsDSH {
		dshIDs = append(dshIDs, linked.ProjectID.String())
	}
	return openapi.ProjectSensitiveREDCap{
		ProjectTreIds:   treIDs,
		ProjectDshIds:   dshIDs,
		Id:              project.ProjectID.String(),
		Name:            project.Project.Name,
		Description:     project.Description,
		StudyId:         project.Project.StudyID.String(),
		StudyTitle:      project.Project.Study.Title,
		StudyOwner:      h.optionalStudyOwnerSummary(&project.Project.Study),
		EnvironmentName: string(project.Project.Environment.Name),
		Assets:          &assets,
		AssetIds:        assetIDs,
		Status:          openapi.ProjectSensitiveREDCapStatus(project.Status),
		RedcapProjectId: *project.RedcapProjectID,
	}
}

func optionalInt(i *uint) *int {
	if i == nil {
		return nil
	}
	return new(int(*i))
}
