package studies

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"github.com/ucl-arc-tre/portal/internal/config"
	"github.com/ucl-arc-tre/portal/internal/controller/entra"
	s3 "github.com/ucl-arc-tre/portal/internal/controller/s3/object"
	"github.com/ucl-arc-tre/portal/internal/graceful"
	openapi "github.com/ucl-arc-tre/portal/internal/openapi/web"
	"github.com/ucl-arc-tre/portal/internal/types"
	"github.com/ucl-arc-tre/portal/internal/validation"
	"gorm.io/gorm"
)

func (s *Service) validateContract(ctx context.Context, studyId uuid.UUID, data openapi.ContractBase) error {
	if !validation.ContractNamePattern.MatchString(data.Title) {
		return types.NewErrClientInvalidObjectF("Title must be between 2 and 100 characters")
	}

	if signatory := data.OrganisationSignatory; signatory != nil {
		organisationSignatoryPattern := regexp.MustCompile(`^[^@]+@` + config.EntraTenantPrimaryDomain() + `$`)
		if !organisationSignatoryPattern.MatchString(*signatory) || entra.IsExternalUsername(types.Username(*signatory)) {
			return types.NewErrClientInvalidObjectF("Organisation signatory must be a valid internal email")
		}

		signatoryUsernames, err := s.entra.FindUsernames(ctx, *data.OrganisationSignatory)
		if err != nil {
			log.Err(err).Msg("Failed to find usernames from entra")
			return types.NewErrClientInvalidObjectF("Failed to lookup organisation signatory in EntraID")
		} else if len(signatoryUsernames) != 1 {
			log.Debug().Any("signatoryUsernames", signatoryUsernames).Msg("Found organisation Signatory")
			return types.NewErrClientInvalidObjectF("Organisation signatory did not match one person")
		}
	}

	if data.OtherSignatories != nil && !validation.OtherSignatoriesStringPattern.MatchString(*data.OtherSignatories) {
		return types.NewErrClientInvalidObjectF("OtherSignatories must be a short string")
	}

	if data.ThirdPartyName != nil && !validation.ContractNamePattern.MatchString(*data.ThirdPartyName) {
		return types.NewErrClientInvalidObjectF("Third party name must be between 2 and 100 characters")
	}

	if !data.Status.Valid() {
		return types.NewErrClientInvalidObjectF("Status must be active, or closed")
	}

	if data.StartDate == nil {
		return types.NewErrClientInvalidObjectF("Start date is required")
	}

	// Validate start date format
	startDate, err := time.Parse(config.DateFormat, *data.StartDate)
	if err != nil {
		return types.NewErrClientInvalidObjectF("Invalid start date format")
	}

	if data.ExpiryDate == nil {
		return types.NewErrClientInvalidObjectF("Expiry date is required")
	}

	// Validate expiry date format
	expiryDate, err := time.Parse(config.DateFormat, *data.ExpiryDate)
	if err != nil {
		return types.NewErrClientInvalidObjectF("Invalid expiry date format")
	}

	if !startDate.Before(expiryDate) {
		return types.NewErrClientInvalidObjectF("Start date must be before expiry date")
	}

	var numExistingAssets int64
	err = s.db.Model(types.Asset{}).Where("study_id = ? AND id in ?", studyId, data.AssetIds).Count(&numExistingAssets).Error
	if err != nil {
		log.Err(err).Msg("Failed to find matching assets")
		return types.NewErrClientInvalidObjectF("Failed to find matching assets")
	} else if numExistingAssets != int64(len(data.AssetIds)) {
		return types.NewErrClientInvalidObjectF("Did not find existing study assets")
	}

	return nil
}

func (s *Service) CreateContract(
	ctx context.Context,
	studyID uuid.UUID,
	data openapi.ContractBase,
	creator types.User,
) (*types.Contract, error) {
	log.Debug().Msg("Storing contract")

	if err := s.validateContract(ctx, studyID, data); err != nil {
		return nil, err
	}

	contract, err := contractFromBase(data)
	if err != nil {
		return nil, err
	}
	contract.StudyID = studyID
	contract.CreatorUserID = creator.ID

	if data.OrganisationSignatory != nil {
		signatory, err := s.persistedContractSignatory(ctx, *data.OrganisationSignatory)
		if err != nil {
			return nil, err
		}
		contract.SignatoryUserId = &signatory.ID
		contract.SignatoryUser = signatory
	}

	// Store the contract metadata in the database first to generate an ID
	if err := s.db.Create(&contract).Error; err != nil {
		return nil, types.NewErrFromGorm(err, "failed to create contract metadata")
	}

	return contract, nil
}

func (s *Service) GetContract(studyID uuid.UUID, contractID uuid.UUID) (*types.Contract, error) {
	contract := types.Contract{}
	result := s.db.Model(&contract).
		Preload("Objects").
		Preload("Assets").
		Preload("SignatoryUser").
		Where("id = ? AND study_id = ?", contractID, studyID).
		First(&contract)
	return &contract, types.NewErrFromGorm(result.Error, "failed to get contract")
}

func (s *Service) CreateContractObject(
	ctx context.Context,
	studyID uuid.UUID,
	obj ContractObject,
) (*types.ContractObjectMetadata, error) {
	if err := s.checkContractExists(studyID, obj.Meta.ContractID); err != nil {
		return nil, err
	}

	if !validation.IsValidContractFilename(obj.Meta.Filename) {
		return nil, types.NewErrInvalidObject("filename was invalid")
	}

	log.Debug().Str("contractID", obj.Meta.ContractID.String()).Msg("Storing contract")

	// Start a database transaction
	tx := s.db.Begin()
	defer graceful.RollbackTransactionOnPanic(tx)

	// Store the contract metadata in the database first to generate an ID
	if err := tx.Create(&obj.Meta).Error; err != nil {
		tx.Rollback()
		return nil, types.NewErrFromGorm(err, "failed to save contract metadata")
	}

	// Store the PDF file in S3 using the generated primary key ID from the database
	metadata := s3.ObjectMetadata{
		Id:   obj.Meta.ID,
		Kind: s3.ContractKind,
	}
	if err := s.s3.StoreObject(ctx, metadata, obj.Object); err != nil {
		tx.Rollback()
		return nil, err
	}

	return &obj.Meta, commitTransaction(tx)
}

func (s *Service) GetContractObject(ctx context.Context,
	studyID uuid.UUID,
	contractID uuid.UUID,
	contractObjectID uuid.UUID,
) (types.S3Object, error) {
	log.Debug().Any("contractID", contractID).Msg("Getting contract")

	if err := s.checkContractObjectExists(studyID, contractID, contractObjectID); err != nil {
		return types.S3Object{}, err
	}

	metadata := s3.ObjectMetadata{
		Id:   contractObjectID,
		Kind: s3.ContractKind,
	}
	return s.s3.GetObject(ctx, metadata)
}

func (s *Service) DeleteContractObject(ctx context.Context,
	studyID uuid.UUID,
	contractID uuid.UUID,
	contractObjectID uuid.UUID,
) error {
	if err := s.checkContractObjectExists(studyID, contractID, contractObjectID); err != nil {
		return err
	}

	tx := s.db.Begin()
	defer graceful.RollbackTransactionOnPanic(tx)

	result := tx.Where("id = ? AND contract_id = ?", contractObjectID, contractID).
		Delete(&types.ContractObjectMetadata{})
	if err := result.Error; err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(err, "Failed to delete contract object metadata")
	}

	metadata := s3.ObjectMetadata{
		Id:   contractObjectID,
		Kind: s3.ContractKind,
	}
	if err := s.s3.DeleteObject(metadata); err != nil {
		tx.Rollback()
		return err
	}

	return commitTransaction(tx)
}

func (s *Service) DeleteContract(studyID uuid.UUID, contractID uuid.UUID) error {
	log.Debug().Any("contractID", contractID).Msg("Deleting contract")

	contract, err := s.GetContract(studyID, contractID)
	if err != nil {
		return err
	}

	if len(contract.Assets) > 0 {
		return types.NewErrClientInvalidObjectF("cannot delete contract that is linked to one or more assets, please unlink the contract from all assets before deleting")
	}

	tx := s.db.Begin()
	defer graceful.RollbackTransactionOnPanic(tx)

	if err := tx.Where("contract_id = ?", contractID).Delete(&types.ContractObjectMetadata{}).Error; err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(err, "failed to delete contract objects")
	}

	for _, obj := range contract.Objects {
		metadata := s3.ObjectMetadata{
			Id:   obj.ID,
			Kind: s3.ContractKind,
		}
		if err := s.s3.DeleteObject(metadata); err != nil {
			tx.Rollback()
			return err
		}
	}

	if err := tx.Where("id = ? AND study_id = ?", contractID, studyID).Delete(&types.Contract{}).Error; err != nil {
		tx.Rollback()
		return types.NewErrFromGorm(err, "failed to delete contract")
	}

	return commitTransaction(tx)
}

func (s *Service) UpdateContract(
	ctx context.Context,
	studyID uuid.UUID,
	contractID uuid.UUID,
	data openapi.ContractBase,
) (*types.Contract, error) {
	log.Debug().Any("contractId", contractID).Msg("Updating contract")

	if err := s.checkContractExists(studyID, contractID); err != nil {
		return nil, err
	}

	if err := s.validateContract(ctx, studyID, data); err != nil {
		return nil, err
	}

	contract, err := contractFromBase(data)
	if err != nil {
		return nil, err
	}
	contract.ID = contractID
	contract.StudyID = studyID

	if data.OrganisationSignatory != nil {
		signatory, err := s.persistedContractSignatory(ctx, *data.OrganisationSignatory)
		if err != nil {
			return nil, err
		}
		contract.SignatoryUserId = &signatory.ID
		contract.SignatoryUser = signatory
	}

	tx := s.db.Begin()
	defer graceful.RollbackTransactionOnPanic(tx)

	result := tx.Model(&types.Contract{}).
		Where("id = ? AND study_id = ?", contractID, studyID).
		Updates(contract)

	if result.Error != nil {
		tx.Rollback()
		return nil, types.NewErrFromGorm(result.Error, "failed to update contract")
	}

	assoc := tx.Model(contract).Association("Assets")
	if err := assoc.Replace(contract.Assets); err != nil {
		tx.Rollback()
		return nil, types.NewErrFromGorm(err, "failed to update contract assets")
	}

	if err := tx.Preload("Assets").Preload("Objects").Preload("SignatoryUser").First(contract, contractID).Error; err != nil {
		tx.Rollback()
		return nil, types.NewErrFromGorm(result.Error, "failed to get updated contract")
	}

	return contract, commitTransaction(tx)
}

func (s *Service) checkContractExists(studyID uuid.UUID, contractID uuid.UUID) error {
	exists := false
	err := s.db.Model(&types.Contract{}).
		Select("count(*) > 0").
		Where("study_id = ? AND id = ?", studyID, contractID).
		Find(&exists).Error
	if err != nil {
		return types.NewErrFromGorm(err, "failed check if contract exists")
	} else if !exists {
		return types.NewNotFoundError(fmt.Errorf("contract did not exist for study [%v]", studyID))
	}
	return nil
}

func (s *Service) checkContractObjectExists(studyID uuid.UUID, contractID uuid.UUID, contractObjectID uuid.UUID) error {
	exists := false
	err := s.db.Model(&types.ContractObjectMetadata{}).
		Joins("INNER JOIN contracts on contracts.id = contract_object_metadata.contract_id").
		Select("count(*) > 0").
		Where("study_id = ? AND contract_id = ? AND contract_object_metadata.id = ?", studyID, contractID, contractObjectID).
		Find(&exists).Error
	if err != nil {
		return types.NewErrFromGorm(err, "failed check if contract exists")
	} else if !exists {
		return types.NewNotFoundError(fmt.Errorf("contract object did not exist"))
	}
	return nil
}

// retrieves all contracts within a study
func (s *Service) StudyContracts(studyID uuid.UUID) ([]types.Contract, error) {
	contracts := []types.Contract{}
	err := s.db.Preload("Assets").Preload("Objects").Preload("SignatoryUser").Where("study_id = ?", studyID).
		Order("created_at DESC").
		Find(&contracts).Error
	return contracts, types.NewErrFromGorm(err, "failed to get asset contracts")
}

func (s *Service) persistedContractSignatory(ctx context.Context, signatory string) (types.User, error) {
	signatoryUsernames, err := s.entra.FindUsernames(ctx, signatory)
	if err != nil {
		return types.User{}, err
	} else if len(signatoryUsernames) != 1 {
		return types.User{}, types.NewErrInvalidObject("failed to find single user signatory in entra")
	}
	return s.users.PersistedUser(signatoryUsernames[0])
}

func contractFromBase(contractBase openapi.ContractBase) (*types.Contract, error) {

	contract := types.Contract{
		Title:            contractBase.Title,
		ThirdPartyName:   contractBase.ThirdPartyName,
		Status:           string(contractBase.Status),
		OtherSignatories: contractBase.OtherSignatories,
	}

	if contractBase.StartDate != nil {
		startDate, err := time.Parse(config.DateFormat, *contractBase.StartDate)
		if err != nil {
			return nil, types.NewErrInvalidObject("invalid start date format")
		}
		contract.StartDate = &startDate
	}

	if contractBase.ExpiryDate != nil {
		expiryDate, err := time.Parse(config.DateFormat, *contractBase.ExpiryDate)
		if err != nil {
			return nil, types.NewErrInvalidObject("invalid end date format")
		}
		contract.ExpiryDate = &expiryDate
	}

	for _, assetID := range contractBase.AssetIds {
		assetUUID, err := uuid.Parse(assetID)
		if err != nil {
			return nil, types.NewErrInvalidObject(err)
		}
		asset := types.Asset{}
		asset.ID = assetUUID
		contract.Assets = append(contract.Assets, asset)
	}

	return &contract, nil
}

func commitTransaction(tx *gorm.DB) error {
	if err := tx.Commit().Error; err != nil {
		return types.NewErrFromGorm(err, "failed to commit contract transaction")
	}
	return nil
}

func applyContractQueryFilters(db *gorm.DB, query ContractQueryParams) *gorm.DB {
	if query.FuzzyTitleOrThirdParty != nil && *query.FuzzyTitleOrThirdParty != "" {
		fuzzy := *query.FuzzyTitleOrThirdParty
		like := "%" + fuzzy + "%"
		db = db.Where("(title % ? OR title ILIKE ? OR third_party_name % ? OR third_party_name ILIKE ?)", fuzzy, like, fuzzy, like)
	}
	if query.Expiry != nil {
		now := time.Now()
		db = db.Where("expiry_date IS NOT NULL")
		switch *query.Expiry {
		case openapi.ExpiryFilterExpired:
			db = db.Where("expiry_date <= ?", now)
		case openapi.ExpiryFilterExpiring:
			db = db.Where("expiry_date > ? AND expiry_date <= ?", now, now.Add(config.ExpiringSoonDuration))
		}
	}
	if query.StartDateFrom != nil {
		db = db.Where("start_date >= ?", query.StartDateFrom.Time)
	}
	if query.StartDateTo != nil {
		db = db.Where("start_date < ?", query.StartDateTo.Add(config.Day)) // inclusive of the whole day
	}
	return db
}

// An explicit sort orders by created date. Otherwise soonest expiry first when filtering by expiry, then newest first
func applyContractOrder(db *gorm.DB, query ContractQueryParams) *gorm.DB {
	if query.Sort != nil && *query.Sort == openapi.Oldest {
		return db.Order("created_at ASC")
	}
	if query.Expiry != nil && query.Sort == nil {
		db = db.Order("expiry_date ASC")
	}
	return db.Order("created_at DESC")
}

// retrieves all contracts across all studies (for admin/IG-ops-type users) filtered by query
func (s *Service) AllContracts(query ContractQueryParams) ([]types.Contract, error) {
	db := applyContractQueryFilters(s.db.Model(&types.Contract{}), query)
	db = applyContractOrder(db, query)
	contracts := []types.Contract{}
	err := db.Preload("Assets").Preload("Objects").
		Limit(query.Limit).Offset(query.Offset).Find(&contracts).Error
	return contracts, types.NewErrFromGorm(err, "failed to get contracts")
}

// retrieves contracts belonging to a study id (filtered by query)
func (s *Service) ContractsByStudyIdsFiltered(query ContractQueryParams, studyIDs ...uuid.UUID) ([]types.Contract, error) {
	db := applyContractQueryFilters(s.db.Model(&types.Contract{}).Where("study_id IN (?)", studyIDs), query)
	db = applyContractOrder(db, query)
	contracts := []types.Contract{}
	err := db.Preload("Assets").Preload("Objects").
		Limit(query.Limit).Offset(query.Offset).Find(&contracts).Error
	return contracts, types.NewErrFromGorm(err, "failed to get contracts")
}
