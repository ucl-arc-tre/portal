package web

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ucl-arc-tre/portal/internal/middleware"
	openapi "github.com/ucl-arc-tre/portal/internal/openapi/web"
	"github.com/ucl-arc-tre/portal/internal/service/environments"
	"github.com/ucl-arc-tre/portal/internal/types"
)

func (h *Handler) GetTokensEnvironment(ctx *gin.Context, environmentParam openapi.GetTokensEnvironmentParamsEnvironment) {
	environmentName, err := tokenEnvironment(string(environmentParam))
	if err != nil {
		setError(ctx, err, "Invalid environment")
		return
	}
	environmentId, err := h.environments.EnvironmentId(environmentName)
	if err != nil {
		setError(ctx, err, "Failed to get environment")
		return
	}
	tokens, err := h.tokens.AllEnvironment(environmentId)
	if err != nil {
		setError(ctx, err, "Failed to get environment API tokens")
		return
	}
	response := []openapi.Token{}
	for _, token := range tokens {
		response = append(response, openapi.Token{
			Id:        token.ID.String(),
			Name:      token.Name,
			ExpiresAt: openapi.FormatTime(token.ExpiresAt),
		})
	}
	ctx.JSON(http.StatusOK, response)
}

func (h *Handler) PostTokensEnvironment(
	ctx *gin.Context,
	environmentParam openapi.PostTokensEnvironmentParamsEnvironment,
) {
	user := middleware.GetUser(ctx)

	request := openapi.TokenRequest{}
	if err := bindJSONOrSetError(ctx, &request); err != nil {
		return
	}
	environmentName, err := tokenEnvironment(string(environmentParam))
	if err != nil {
		setError(ctx, err, "Invalid environment")
		return
	}
	scopes, err := tokenScopes(environmentName, request.Access)
	if err != nil {
		setError(ctx, err, "Invalid token access")
		return
	}
	environmentId, err := h.environments.EnvironmentId(environmentName)
	if err != nil {
		setError(ctx, err, "Failed to get environment")
		return
	}
	token := types.Token{
		ModelAuditable: types.ModelAuditable{Model: types.Model{ID: uuid.New()}},
		Name:           request.Name,
		ExpiresAt:      time.Now().Add(time.Duration(request.ValidForDays) * 24 * time.Hour),
		CreatorUserID:  user.ID,
		EnvironmentID:  environmentId,
	}
	tokenWithValue, err := h.tokens.Create(token, scopes)
	if err != nil {
		setError(ctx, err, "Failed to create API token")
		return
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.Header("Expires", "0")
	ctx.JSON(http.StatusOK, openapi.TokenWithValue{
		Id:        token.ID.String(),
		Value:     tokenWithValue.Value,
		Name:      token.Name,
		ExpiresAt: openapi.FormatTime(token.ExpiresAt),
	})
}

func (h *Handler) DeleteTokensEnvironmentTokenId(
	ctx *gin.Context,
	environmentParam openapi.DeleteTokensEnvironmentTokenIdParamsEnvironment,
	tokenId string,
) {
	environmentName, err := tokenEnvironment(string(environmentParam))
	if err != nil {
		setError(ctx, err, "Invalid environment")
		return
	}

	tokenUUID, err := parseUUIDOrSetError(ctx, tokenId)
	if err != nil {
		return
	}
	environmentId, err := h.environments.EnvironmentId(environmentName)
	if err != nil {
		setError(ctx, err, "Failed to get environment")
		return
	}
	if err := h.tokens.Delete(tokenUUID, environmentId); err != nil {
		setError(ctx, err, "Failed to delete token")
		return
	}
	ctx.Status(http.StatusNoContent)
}

func tokenEnvironment(environment string) (types.EnvironmentName, error) {
	switch environment {
	case "tre":
		return environments.TRE, nil
	case "dsh":
		return environments.DSH, nil
	default:
		return "", types.NewErrClientInvalidObject(fmt.Sprintf("invalid environment: %v", environment))
	}
}

// tokenScopes are the scopes granted to a new token for an environment's API.
// Full access is the default; REDCap access is a read-only subset of the TRE API.
func tokenScopes(environment types.EnvironmentName, access *openapi.TokenAccess) ([]string, error) {
	if access == nil || *access == openapi.Full {
		switch environment {
		case environments.TRE:
			return []string{"tre:r", "tre:w"}, nil
		case environments.DSH:
			return []string{"dsh:r", "dsh:w"}, nil
		}
	} else if *access == openapi.Redcap && environment == environments.TRE {
		return []string{"redcap:r"}, nil
	}
	return nil, types.NewErrClientInvalidObject(fmt.Sprintf("invalid token access for %v", environment))
}
