package users

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"github.com/ucl-arc-tre/portal/internal/config"
	"github.com/ucl-arc-tre/portal/internal/controller/entra"
	openapi "github.com/ucl-arc-tre/portal/internal/openapi/web"
	"github.com/ucl-arc-tre/portal/internal/rbac"
	"github.com/ucl-arc-tre/portal/internal/service/agreements"
	"github.com/ucl-arc-tre/portal/internal/types"
	"github.com/ucl-arc-tre/portal/internal/validation"
	"gorm.io/gorm"
)

func (s *Service) userData(user types.User) (*openapi.UserData, error) {

	userData := &openapi.UserData{
		User: openapi.User{
			Id:       user.ID.String(),
			Username: string(user.Username),
		},
		Roles: []string{},
	}

	attributes, err := s.Attributes(user)
	if err != nil {
		return userData, fmt.Errorf("failed to get attributes for user: %w", err)
	}
	userData.ChosenName = new(string(attributes.ChosenName))
	if attributes.RequestedChosenName != nil {
		userData.RequestedChosenName = new(string(*attributes.RequestedChosenName))
	}

	agreements, err := s.ConfirmedAgreements(user)
	if err != nil {
		return userData, fmt.Errorf("failed to get agreements for user: %w", err)
	}
	userData.Agreements.ConfirmedAgreements = agreements

	roles, err := rbac.Roles(user)
	if err != nil {
		return userData, fmt.Errorf("failed to get roles for user: %w", err)
	}
	for _, role := range roles {
		userData.Roles = append(userData.Roles, string(role))
	}

	trainingRecords, err := s.TrainingRecords(user)
	if err != nil {
		return userData, fmt.Errorf("failed to get training for user: %w", err)
	}
	userData.TrainingRecord.TrainingRecords = trainingRecords
	userData.IsValidApprovedResearcher = confirmedAgreementsIncludeApprovedResearcher(agreements) && trainingRecordsIncludeValidIg(trainingRecords)
	return userData, nil
}

func (s *Service) usersData(users []types.User) ([]openapi.UserData, error) {
	usersData := []openapi.UserData{}
	for _, user := range users {
		userData, err := s.userData(user)
		if err != nil {
			return usersData, err
		}
		usersData = append(usersData, *userData)
	}
	return usersData, nil
}

func (s *Service) CachedUserChosenName(username types.Username) (*types.ChosenName, error) {
	if value, exists := s.chosenNameCache.Get(username); exists {
		return &value, nil
	}
	user, err := s.UserByUsername(username)
	if err != nil {
		return nil, err
	}
	attributes, err := s.Attributes(*user)
	if err != nil {
		return nil, fmt.Errorf("failed to get attributes for user: %w", err)
	}
	chosenName := attributes.ChosenName
	s.chosenNameCache.Add(username, chosenName)
	return &chosenName, nil
}

// Get or create a user for a unique username. Returns the user, whether
// they were created or not and an error
func (s *Service) PersistedUser(username types.Username) (types.User, error) {
	if !username.IsValid() {
		return types.User{}, types.NewErrInvalidObjectF("username [%s] invalid", username)
	}

	user := types.User{}
	result := s.db.Where("username = ?", username).
		Attrs(types.User{
			Username: username,
			Model:    types.Model{CreatedAt: time.Now()},
		}).
		FirstOrCreate(&user)
	if result.Error != nil {
		return user, types.NewErrFromGorm(result.Error, "failed to get or create user")
	}
	if result.RowsAffected == 0 {
		return user, nil
	}
	log.Info().Any("username", username).Msg("User created")
	if err := s.notifications.NotifyToCompleteProfile(user); err != nil {
		log.Err(err).Msg("Failed to notify user to complete profile") // not fatal
	}
	return user, nil
}

// Get or create an external user that is guested into the IdP (e.g. Entra). They may
// have already been created with a username equal to their email,
// which might not be correct
func (s *Service) PersistedExternalUser(username types.Username, email Email) (types.User, error) {
	if username == "" || email == "" {
		return types.User{}, types.NewErrInvalidObject("username or email unset")
	}

	tx := s.db.Begin()
	user := types.User{}

	findResult := tx.Joins("JOIN user_attributes ON user_attributes.user_id = users.id").
		Where("user_attributes.email = ?", email).
		Find(&user)
	if err := findResult.Error; err != nil {
		tx.Rollback()
		return types.User{}, types.NewErrFromGorm(err, "failed to find existing user")
	}
	userExists := findResult.RowsAffected > 0

	if userExists && string(user.Username) != string(username) {
		log.Info().
			Str("email", email).
			Any("currentUsername", user.Username).
			Any("IdPUsername", username).
			Msg("External user already existed with username == email but their IdP username is different")
		user.Username = username
		if err := tx.Where("id = ?", user.ID).Save(&user).Error; err != nil {
			tx.Rollback()
			return types.User{}, types.NewErrFromGorm(err, "failed to update existing user username")
		}
	} else if userExists && string(user.Username) == string(username) {
		log.Debug().Any("username", user.Username).Msg("User already exists with correct username")
	} else if !userExists {
		createResult := tx.Where("username = ?", username).
			Attrs(types.User{Username: username}).
			FirstOrCreate(&user)
		if err := createResult.Error; err != nil {
			tx.Rollback()
			return types.User{}, types.NewErrFromGorm(err, "failed to create new user")
		}

		attrs := types.UserAttributes{UserID: user.ID}
		attrsResult := tx.Where(&attrs).Assign(types.UserAttributes{Email: email}).FirstOrCreate(&attrs)
		if err := attrsResult.Error; err != nil {
			tx.Rollback()
			return types.User{}, types.NewErrFromGorm(err, "failed to set email for existing user")
		}

		log.Info().Str("email", email).Any("username", username).Msg("External user created")
	}
	if err := tx.Commit().Error; err != nil {
		return user, types.NewErrFromGorm(err, "failed to persist external user transaction")
	}
	if !userExists {
		if err := s.notifications.NotifyToCompleteProfile(user); err != nil {
			log.Err(err).Msg("Failed to notify user to complete profile") // not fatal
		}
	}
	return user, nil
}

func (s *Service) UserExistsWithEmailOrUsername(ctx context.Context, value string) (bool, error) {
	var count int64
	result := s.db.Model(&types.User{}).
		Joins("LEFT JOIN user_attributes ON user_attributes.user_id = users.id").
		Where("user_attributes.email = ? OR username = ?", value, value).
		Count(&count)
	if err := result.Error; err != nil {
		return false, types.NewErrFromGorm(err, "failed to get user")
	}
	if count == 0 {
		return false, nil
	}
	exists, err := s.entra.UserExists(ctx, types.Username(value))
	return exists, err
}

func (s *Service) IsStaff(ctx context.Context, user types.User) (bool, error) {
	return s.entra.IsStaffMember(ctx, user.Username)
}

func (s *Service) UserById(id uuid.UUID) (*types.User, error) {
	return s.findUser(&types.User{Model: types.Model{ID: id}})
}

func (s *Service) UserByUsername(username types.Username) (*types.User, error) {
	return s.findUser(&types.User{Username: username})
}

func (s *Service) UserIds(usernames ...types.Username) (map[types.Username]uuid.UUID, error) {
	users := []types.User{}
	result := s.db.Where("username in ?", usernames).Find(&users)
	if result.Error != nil {
		return map[types.Username]uuid.UUID{}, types.NewErrFromGorm(result.Error)
	}
	userIds := map[types.Username]uuid.UUID{}
	for _, user := range users {
		userIds[user.Username] = user.ID
	}
	return userIds, nil
}

func (s *Service) findUser(user *types.User) (*types.User, error) {
	result := s.db.Where(user).First(user)
	return user, types.NewErrFromGorm(result.Error)
}

// Find a user by a search query, which may be the start of an username, email address
// or chosen name. If no results are found then falls back to querying entra and
// matching on usernames
func (s *Service) Find(ctx context.Context, query string) ([]openapi.UserData, error) {
	if !validation.UsersSearchQueryPattern.MatchString(query) {
		return []openapi.UserData{}, types.NewErrInvalidObject("invalid users query")
	}

	portalUsers := []types.User{}

	dbLikeQuery := "%" + query + "%"
	result := s.db.Model(&types.User{}).
		Joins("LEFT JOIN user_attributes ON user_attributes.user_id = users.id").
		Where("username ILIKE ? OR user_attributes.email ILIKE ? OR user_attributes.chosen_name ILIKE ?", dbLikeQuery, dbLikeQuery, dbLikeQuery).
		Limit(100).
		Find(&portalUsers)

	if result.Error != nil {
		return []openapi.UserData{}, types.NewErrFromGorm(result.Error, "failed to query users")
	}
	portalUserIds := []uuid.UUID{}
	for _, portalUser := range portalUsers {
		portalUserIds = append(portalUserIds, portalUser.ID)
	}

	entraUsernames, err := s.entra.FindUsernames(ctx, query)
	if err != nil {
		log.Err(err).Msg("Failed to query entra for additional users")
	}
	entraUsers := []types.User{}
	if len(portalUserIds) > 0 && len(entraUsernames) > 0 {
		result = s.db.Where("username IN (?) AND id NOT IN (?)", entraUsernames, portalUserIds).Find(&entraUsers)
	} else if len(entraUsernames) > 0 {
		result = s.db.Where("username IN (?)", entraUsernames).Find(&entraUsers)
	}
	if result.Error != nil {
		return []openapi.UserData{}, types.NewErrFromGorm(result.Error)
	}

	return s.usersData(append(portalUsers, entraUsers...))
}

func (s *Service) AllUsers(ctx context.Context, query UserQueryParams) ([]openapi.UserData, error) {
	db, err := s.applyUserQueryFilters(ctx, s.db.Model(&types.User{}), query)
	if err != nil {
		return []openapi.UserData{}, err
	}

	users := []types.User{}
	err = db.Order("username ASC").
		Limit(query.Limit).
		Offset(query.Offset).
		Find(&users).Error
	if err != nil {
		return []openapi.UserData{}, types.NewErrFromGorm(err, "failed to query users")
	}
	return s.usersData(users)
}

func (s *Service) applyUserQueryFilters(ctx context.Context, db *gorm.DB, query UserQueryParams) (*gorm.DB, error) {
	if query.FuzzyUsernameEmailOrName != nil {
		if !validation.UsersSearchQueryPattern.MatchString(*query.FuzzyUsernameEmailOrName) {
			return nil, types.NewErrInvalidObject("invalid users query")
		}
		dbLikeQuery := "%" + *query.FuzzyUsernameEmailOrName + "%"
		attributeMatches := s.db.Model(&types.UserAttributes{}).
			Select("user_id").
			Where("email ILIKE ? OR chosen_name ILIKE ?", dbLikeQuery, dbLikeQuery)

		entraUsernames, err := s.entra.FindUsernames(ctx, *query.FuzzyUsernameEmailOrName)
		if err != nil {
			log.Err(err).Msg("Failed to query entra for additional users")
		}
		if len(entraUsernames) > 0 {
			db = db.Where("username ILIKE ? OR id IN (?) OR username IN ?", dbLikeQuery, attributeMatches, entraUsernames)
		} else {
			db = db.Where("username ILIKE ? OR id IN (?)", dbLikeQuery, attributeMatches)
		}
	}

	if query.Training != nil {
		trainingExpiredBefore := time.Now().Add(-config.TrainingValidity)
		latestTraining := s.db.Model(&types.UserTrainingRecord{}).Select("user_id").Group("user_id")
		switch *query.Training {
		case openapi.TrainingStatusFilterValid:
			db = db.Where("id IN (?)", latestTraining.Having("MAX(completed_at) > ?", trainingExpiredBefore))
		case openapi.TrainingStatusFilterExpiring:
			db = db.Where("id IN (?)", latestTraining.Having(
				"MAX(completed_at) > ? AND MAX(completed_at) <= ?",
				trainingExpiredBefore, trainingExpiredBefore.Add(config.ExpiringSoonDuration),
			))
		case openapi.TrainingStatusFilterExpired:
			db = db.Where("id IN (?)", latestTraining.Having("MAX(completed_at) <= ?", trainingExpiredBefore))
		case openapi.TrainingStatusFilterNone:
			db = db.Where("id NOT IN (?)", s.db.Model(&types.UserTrainingRecord{}).Select("user_id"))
		}
	}

	var err error
	if query.ApprovedResearcher != nil {
		if db, err = whereHasRole(db, rbac.ApprovedResearcher, *query.ApprovedResearcher); err != nil {
			return nil, err
		}
	}
	if query.Staff != nil {
		if db, err = whereHasRole(db, rbac.Staff, *query.Staff); err != nil {
			return nil, err
		}
	}
	return db, nil
}

// Filter users by whether they have (or don't have) an RBAC role
func whereHasRole(db *gorm.DB, role rbac.RoleName, hasRole bool) (*gorm.DB, error) {
	userIds, err := rbac.UserIdsWithRole(role)
	if err != nil {
		return nil, err
	}
	if hasRole {
		return db.Where("id IN ?", userIds), nil
	} else if len(userIds) == 0 {
		return db, nil
	}
	return db.Where("id NOT IN ?", userIds), nil
}

func (s *Service) UserDataById(userId uuid.UUID) (*openapi.UserData, error) {
	user := types.User{}
	if err := s.db.Where("id = ?", userId).First(&user).Error; err != nil {
		return nil, types.NewErrFromGorm(err, "failed to find user")
	}
	return s.userData(user)
}

func (s *Service) AllApprovedResearchers() ([]ApprovedResearcherExportRecord, error) {
	records := []ApprovedResearcherExportRecord{}

	result := s.dbApprovedResearcherJoins().
		Select(
			"users.username, " +
				"MAX(user_training_records.completed_at) as training_complete_at, " +
				"MAX(user_agreement_confirmations.created_at) as agreed_at",
		).
		Group("users.username").
		Scan(&records)
	if result.Error != nil {
		return nil, types.NewErrFromGorm(result.Error, "failed to count approved researchers")
	}
	return records, nil
}

func (s *Service) All() ([]types.User, error) {
	users := []types.User{}
	err := s.db.Find(&users).Error
	return users, types.NewErrFromGorm(err, "failed to find users")
}

func (s *Service) dbApprovedResearcherJoins() *gorm.DB {
	return s.db.Model(&types.User{}).
		Joins("INNER JOIN user_agreement_confirmations ON users.id = user_id").
		Joins("INNER JOIN agreements ON user_agreement_confirmations.agreement_id = agreements.id").
		Joins("INNER JOIN user_training_records ON users.id = user_training_records.user_id").
		Where("agreements.type = ? AND (user_training_records.kind = ? OR user_training_records.kind = ?)", agreements.ApprovedResearcherType, types.TrainingKindNHSD, types.TrainingKindUCLHIg)
}

func (s *Service) AssignEntraAttributes(ctx context.Context, user types.User) error {
	attrs := types.UserAttributes{UserID: user.ID}
	data, err := s.entra.UserData(ctx, user.Username)
	if errors.Is(err, types.ErrNotFound) {
		attrs.IsStaff = new(false) // cannot be staff if not in entra
	} else if err != nil {
		return err
	} else {
		attrs.IsStaff = new(data.IsStaff())
	}
	if entra.IsExternalUsername(user.Username) {
		// externals already have a set email address - do nothing
	} else if data != nil && data.Email != nil {
		attrs.Email = *data.Email
	}
	err = s.db.
		Where("user_id = ?", attrs.UserID).
		Assign(attrs).
		FirstOrCreate(&attrs).Error
	return types.NewErrFromGorm(err, "failed to assign email")
}
