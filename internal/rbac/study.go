package rbac

import (
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/ucl-arc-tre/portal/internal/types"
)

const (
	studyPrefix = "study"
	StudyOwner  = StudyRoleName("owner")
)

type StudyRoleName string

type StudyRole struct {
	StudyID uuid.UUID
	Name    StudyRoleName
}

func (s StudyRole) RoleName() RoleName {
	return RoleName(fmt.Sprintf("%s%s%v%s%v", studyPrefix, objectRoleDelimiter, s.StudyID, objectRoleDelimiter, s.Name))
}

// Add the information asset owner role to a user, given a study
func AddIAORole(user types.User, study types.Study) error {
	if study.Owner.ID != user.ID {
		return nil
	}
	approved, err := HasRole(user, ApprovedStaffResearcher)
	if err != nil || !approved {
		return err
	}
	_, err = AddRole(user, InformationAssetOwner)
	return err
}

// Add the information asset administrator role to a user, given a study
func AddIAARole(user types.User, study types.Study) error {
	if !study.IsStudyAdmin(user) {
		return nil
	}
	approved, err := HasRole(user, ApprovedStaffResearcher)
	if err != nil || !approved {
		return err
	}
	_, err = AddRole(user, InformationAssetAdministrator)
	return err
}

func makeStudyOwnerRole(studyId uuid.UUID) StudyRole {
	return StudyRole{StudyID: studyId, Name: StudyOwner}
}

func mustMakeStudyRole(role RoleName) StudyRole {
	parts := strings.Split(string(role), objectRoleDelimiter)
	if len(parts) != 3 || parts[0] != studyPrefix {
		panic("not a study role")
	}
	return StudyRole{StudyID: uuid.MustParse(parts[1]), Name: StudyRoleName(parts[2])}
}

func isStudyRole(role RoleName) bool {
	return strings.HasPrefix(string(role), studyPrefix)
}
