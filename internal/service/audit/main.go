package audit

import (
	"fmt"
	"strings"

	"github.com/ucl-arc-tre/portal/internal/types"
	"gorm.io/gorm"
)

func LogStudyFeedback(tx *gorm.DB, reviewer types.User, feedback types.StudyFeedback) error {
	var study types.Study
	if err := tx.First(&study, "id = ?", feedback.StudyID).Error; err != nil {
		return types.NewErrFromGorm(err, "failed to get study for feedback audit event")
	}

	body := fmt.Sprintf("Study review status changed to '%s'.", feedback.Status)
	if feedback.Feedback != nil && *feedback.Feedback != "" {
		body += "\nFeedback: " + *feedback.Feedback
	}

	event := types.AuditEvent{
		UserID:    reviewer.ID,
		Operation: types.AuditOperationUpdate,
		Object:    study.EventObject(),
		Body:      body,
	}
	return createOrError(tx, &event, "failed to record study feedback audit event")
}

func LogTrainingUpdate(tx *gorm.DB, updater types.User, record types.UserTrainingRecord) error {
	event := types.AuditEvent{
		UserID:    updater.ID,
		Operation: types.AuditOperationUpdate,
		Object: types.AuditEventObject{
			ID:   record.ID,
			Type: types.AuditEventObjectTypeTrainingRecord,
		},
		Body: fmt.Sprintf("Training '%s' updated to completed at '%s'", record.Kind, marshalTime(record.CompletedAt)),
	}
	return createOrError(tx, &event, "failed to record training update audit event")
}

func LogStudyCreation(tx *gorm.DB, creator types.User, study types.Study) error {
	event := types.AuditEvent{
		UserID:    creator.ID,
		Operation: types.AuditOperationCreate,
		Object:    study.EventObject(),
		Body:      fmt.Sprintf("Study '%s' created.", study.Title),
	}
	return createOrError(tx, &event, "failed to record study creation audit event")
}

func LogStudyAdministratorAssignment(tx *gorm.DB, updater types.User, administrator types.User, study types.Study) error {
	event := types.AuditEvent{
		UserID:    updater.ID,
		Operation: types.AuditOperationUpdate,
		Object:    study.EventObject(),
		Body:      fmt.Sprintf("User '%s' (%s) assigned as an administrator of study '%s'.", administrator.Username, administrator.ID, study.Title),
	}
	return createOrError(tx, &event, "failed to record study administrator assignment audit event")
}

func LogStudyAdministratorRemoval(tx *gorm.DB, updater types.User, administrator types.User, study types.Study) error {
	event := types.AuditEvent{
		UserID:    updater.ID,
		Operation: types.AuditOperationUpdate,
		Object:    study.EventObject(),
		Body:      fmt.Sprintf("User '%s' (%s) removed as an administrator of study '%s'.", administrator.Username, administrator.ID, study.Title),
	}
	return createOrError(tx, &event, "failed to record study administrator removal audit event")
}

func LogStudyOwnerChangeRequest(tx *gorm.DB, requester types.User, study types.Study, fromOwner types.User, toOwner types.User) error {
	event := types.AuditEvent{
		UserID:    requester.ID,
		Operation: types.AuditOperationUpdate,
		Object:    study.EventObject(),
		Body:      fmt.Sprintf("Study owner change requested from '%s' (%s) to '%s' (%s).", fromOwner.Username, fromOwner.ID, toOwner.Username, toOwner.ID),
	}
	return createOrError(tx, &event, "failed to record study owner change request audit event")
}

func LogStudyOwnerChangeApproval(tx *gorm.DB, approver types.User, study types.Study, fromOwner types.User, toOwner types.User) error {
	event := types.AuditEvent{
		UserID:    approver.ID,
		Operation: types.AuditOperationUpdate,
		Object:    study.EventObject(),
		Body:      fmt.Sprintf("Study owner change approved from '%s' (%s) to '%s' (%s).", fromOwner.Username, fromOwner.ID, toOwner.Username, toOwner.ID),
	}
	return createOrError(tx, &event, "failed to record study owner change approval audit event")
}

func LogStudySignoff(tx *gorm.DB, signer types.User, study types.Study) error {
	event := types.AuditEvent{
		UserID:    signer.ID,
		Operation: types.AuditOperationUpdate,
		Object:    study.EventObject(),
		Body:      fmt.Sprintf("Study '%s' signed off.", study.Title),
	}
	return createOrError(tx, &event, "failed to record study signoff audit event")
}

func LogProjectCreation(tx *gorm.DB, creator types.User, project types.Project) error {
	event := types.AuditEvent{
		UserID:    creator.ID,
		Operation: types.AuditOperationCreate,
		Object:    project.EventObject(),
		Body:      fmt.Sprintf("Project '%s' created.", project.Name),
	}
	return createOrError(tx, &event, "failed to record project creation audit event")
}

func LogProjectSensitiveRedcapDeployedInRedcap(tx *gorm.DB, creator types.User, project types.Project, redcapProjectID int) error {
	event := types.AuditEvent{
		UserID:    creator.ID,
		Operation: types.AuditOperationUpdate,
		Object:    project.EventObject(),
		Body:      fmt.Sprintf("Project '%s' deployed in REDCap with REDCap project ID %d.", project.Name, redcapProjectID),
	}
	return createOrError(tx, &event, "failed to record REDCap project deployment audit event")
}

// LogProjectSensitiveRedcapLinks records the full set of TRE and DSH projects linked to a REDCap project.
// Linked projects must have their Project preloaded.
func LogProjectSensitiveRedcapLinks(tx *gorm.DB, updater types.User, project types.Project, treProjects []types.ProjectTRE, dshProjects []types.ProjectDSH) error {
	body := fmt.Sprintf("Linked projects for REDCap project '%s':", project.Name)
	treNames := []string{}
	for _, tre := range treProjects {
		if tre.Project.Name == "" {
			return types.NewErrInvalidObject("linked TRE project missing name")
		}
		treNames = append(treNames, fmt.Sprintf("'%s' (%s)", tre.Project.Name, tre.ProjectID))
	}
	dshNames := []string{}
	for _, dsh := range dshProjects {
		if dsh.Project.Name == "" {
			return types.NewErrInvalidObject("linked DSH project missing name")
		}
		dshNames = append(dshNames, fmt.Sprintf("'%s' (%s)", dsh.Project.Name, dsh.ProjectID))
	}
	body += "\nTRE: " + joinOrNone(treNames) + "\nDSH: " + joinOrNone(dshNames)

	event := types.AuditEvent{
		UserID:    updater.ID,
		Operation: types.AuditOperationUpdate,
		Object:    project.EventObject(),
		Body:      body,
	}
	return createOrError(tx, &event, "failed to record REDCap project links audit event")
}

func joinOrNone(items []string) string {
	if len(items) == 0 {
		return "none."
	}
	return strings.Join(items, ", ") + "."
}

func LogProjectTREApproval(tx *gorm.DB, approver types.User, project types.Project) error {
	event := types.AuditEvent{
		UserID:    approver.ID,
		Operation: types.AuditOperationUpdate,
		Object:    project.EventObject(),
		Body:      fmt.Sprintf("TRE project '%s' approved.", project.Name),
	}
	return createOrError(tx, &event, "failed to record project TRE approval audit event")
}

func LogProjectTREMemberAssignment(tx *gorm.DB, updater types.User, bindings []types.ProjectTRERoleBinding, project types.Project) error {
	body := fmt.Sprintf("TRE member role assignments for project '%s':", project.Name)
	if len(bindings) == 0 {
		body += " none."
	}
	for _, binding := range bindings {
		if binding.User.Username == "" {
			return types.NewErrInvalidObject("user missing username")
		}
		body += fmt.Sprintf("\nUser %s (%s): '%s'.", binding.User.Username, binding.UserID, binding.Role)
	}

	event := types.AuditEvent{
		UserID:    updater.ID,
		Operation: types.AuditOperationUpdate,
		Object:    project.EventObject(),
		Body:      body,
	}
	return createOrError(tx, &event, "failed to record project TRE member assignment audit event")
}

func LogProjectAccessReviewSignoff(tx *gorm.DB, signer types.User, project types.Project) error {
	event := types.AuditEvent{
		UserID:    signer.ID,
		Operation: types.AuditOperationUpdate,
		Object:    project.EventObject(),
		Body:      fmt.Sprintf("Access review for project '%s' signed off.", project.Name),
	}
	return createOrError(tx, &event, "failed to record project access review signoff audit event")
}

func LogProjectTREDeleted(tx *gorm.DB, deleter types.User, project types.Project) error {
	event := types.AuditEvent{
		UserID:    deleter.ID,
		Operation: types.AuditOperationDelete,
		Object:    project.EventObject(),
		Body:      fmt.Sprintf("TRE project '%s' deleted.", project.Name),
	}
	return createOrError(tx, &event, "failed to record project TRE deletion audit event")
}
