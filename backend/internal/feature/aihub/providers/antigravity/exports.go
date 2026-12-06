package antigravity

import (
	"context"

	"mote/backend/internal/feature/aihub/model"
)

const (
	AuthContextSentinelKey   = agAuthContextSentinelKey
	UserStatusSentinelKey    = agUserStatusSentinelKey
	DesktopForceFileTokenEnv = agDesktopForceFileTokenEnv
	RequiredAICodeScope      = agRequiredAICodeScope
	WinCredMaxPayloadBytes   = agWinCredMaxPayloadBytes
	WinCredTooLargeErrCode   = agWinCredTooLargeErrCode
	EnvOAuthClientID         = envAntigravityOAuthClientID
	EnvOAuthClientSecret     = envAntigravityOAuthClientSecret
)

type (
	GoogleAPIError  = agGoogleAPIError
	TokenResponse   = agTokenResponse
	ReleaseManifest = agyReleaseManifest
	CLIQuotaOutcome = agyCLIQuotaOutcome
	CLIQuotaError   = agyCLIQuotaError
)

var (
	CreateOAuthInfo                 = agCreateOAuthInfo
	CreateUnifiedTopicEntry         = agCreateUnifiedTopicEntry
	ExtractRefreshTokenFromUnified  = agExtractRefreshTokenFromUnifiedOAuth
	ExtractUserStatusEmail          = agExtractUserStatusEmail
	PrepareWinCredPayload           = agPrepareWinCredPayload
	RemoveUnifiedTopicEntry         = agRemoveUnifiedTopicEntry
	ExtractAgyFromTarGz             = extractAgyFromTarGz
	IsAgyInstallBusyPhase           = isAgyInstallBusyPhase
	IsSpuriousSubscriptionError     = isSpuriousAGSubscriptionError
	PreservePreviousQuota           = preservePreviousAGQuota
	SanitizeProjectMetadata         = sanitizeAntigravityProjectMetadata
	VerifyAgyCLIProfileIdentity     = verifyAgyCLIProfileIdentity
	VerifyFileSHA512                = verifyFileSHA512
)

func (d *Driver) FetchQuotaViaCLI(ctx context.Context, acc model.StoredAntigravityAccount) (*CLIQuotaOutcome, *CLIQuotaError) {
	return d.fetchAntigravityQuotaViaCLI(ctx, acc)
}
func (d *Driver) MarkStaleError(ctx context.Context, accountID, errMsg string, errCode int, reason, validationURL string, reauth bool) {
	d.markAntigravityStaleError(ctx, accountID, errMsg, errCode, reason, validationURL, reauth)
}
func (d *Driver) RefreshToken(ctx context.Context, refreshToken string) (TokenResponse, string, error) {
	return d.refreshAntigravityToken(ctx, refreshToken)
}
func (d *Driver) ResolveOAuthClient() (string, string, error) {
	return d.resolveAntigravityOAuthClient()
}
func (d *Driver) UpsertAccount(ctx context.Context, email, displayName string, tok TokenResponse, reauthTargetID string) (model.StoredAntigravityAccount, error) {
	return d.upsertAntigravityAccount(ctx, email, displayName, tok, reauthTargetID)
}
func (d *Driver) ValidateAgyManifest(m ReleaseManifest) (ReleaseManifest, string, string) {
	return d.validateAgyManifest(m)
}
