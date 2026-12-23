package types

import (
	"time"

	"github.com/google/uuid"
)

const (
	VerificationKeyKindEd25519 = VerificationKeyKind("ed25519")

	TokenAccessFull            = TokenAccessLevel("full")
	TokenAccessSensitiveRedcap = TokenAccessLevel("sensitiveredcap")
)

type (
	TokenAccessLevel string
	TokenScopes      []string
)

type TokenAccess struct {
	Level  TokenAccessLevel
	Scopes TokenScopes
}

func TokenAccessTREFull() TokenAccess {
	return TokenAccess{
		Level:  TokenAccessFull,
		Scopes: TokenScopes{"tre:r", "tre:w"},
	}
}

func TokenAccessTRESensitiveRedcap() TokenAccess {
	return TokenAccess{
		Level:  TokenAccessSensitiveRedcap,
		Scopes: TokenScopes{"sensitiveredcap:r"},
	}
}

func TokenAccessDsh() TokenAccess {
	return TokenAccess{
		Level:  TokenAccessFull,
		Scopes: TokenScopes{"dsh:r", "dsh:w"},
	}
}

type VerificationKeyKind string

type Token struct {
	ModelAuditable
	Name      string           `gorm:"not null"`
	ExpiresAt time.Time        `gorm:"not null"`
	Access    TokenAccessLevel `gorm:"not null;default:full"`

	EnvironmentID     uuid.UUID
	VerificationKeyID uuid.UUID `gorm:"not null;index"`
	CreatorUserID     uuid.UUID `gorm:"not null;index"`

	// Relationships
	CreatorUser     User                 `gorm:"foreignKey:CreatorUserID"`
	VerificationKey TokenVerificationKey `gorm:"foreignKey:VerificationKeyID"`
	Environment     Environment          `gorm:"foreignKey:EnvironmentID"`
}

type TokenVerificationKey struct {
	ModelAuditable
	Kind        VerificationKeyKind `gorm:"not null;index"`
	ValueBase64 string              `gorm:"not null"`
}
