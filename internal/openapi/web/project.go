package openapi

import (
	"github.com/google/uuid"
	"github.com/ucl-arc-tre/portal/internal/types"
)

type ProjectWithAssets interface {
	AssetUUIDs() ([]uuid.UUID, error)
}

func (p ProjectTRERequest) AssetUUIDs() ([]uuid.UUID, error) {
	return parseManyUUID(p.AssetIds)
}

func (p ProjectTREUpdate) AssetUUIDs() ([]uuid.UUID, error) {
	return parseManyUUID(p.AssetIds)
}

func (p ProjectTRERequest) Base() ProjectTREBase {
	return ProjectTREBase{
		RequestedStorageGb:         p.RequestedStorageGb,
		ExternalEncryptionEnabled:  p.ExternalEncryptionEnabled,
		NumRequiredEgressApprovals: p.NumRequiredEgressApprovals,
		AssetIds:                   p.AssetIds,
		Members:                    p.Members,
		AirlockOutboundWhitelist:   p.AirlockOutboundWhitelist,
		AirlockSshWhitelist:        p.AirlockSshWhitelist,
	}
}

func (p GetProjectsParams) Valid() bool {
	bothQueryAndOwnerSet := p.Query != nil && p.Owner != nil
	return !bothQueryAndOwnerSet
}

func (p GetProjectsParams) QueryIsOwnerUsername() bool {
	return queryIsOwnerUsername(p.Query)
}

func parseManyUUID(values []string) ([]uuid.UUID, error) {
	uuids := []uuid.UUID{}
	for _, value := range values {
		assetUUID, err := uuid.Parse(value)
		if err != nil {
			return uuids, types.NewErrInvalidObjectF("invalid ID format: %s", value)
		}
		uuids = append(uuids, assetUUID)
	}
	return uuids, nil
}

func (p ProjectSensitiveREDCapRequest) AssetUUIDs() ([]uuid.UUID, error) {
	return parseManyUUID(p.AssetIds)
}

func (p ProjectSensitiveREDCapUpdate) AssetUUIDs() ([]uuid.UUID, error) {
	return parseManyUUID(p.AssetIds)
}
