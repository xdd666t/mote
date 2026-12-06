package aihub

import (
	"context"
	"path/filepath"
	"strings"

	"mote/backend/internal/feature/aihub/fingerprint"
	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/oauth"
	"mote/backend/internal/feature/aihub/providers/antigravity"
	"mote/backend/internal/feature/aihub/providers/codex"
	"mote/backend/internal/feature/aihub/providers/cursor"
	"mote/backend/internal/feature/aihub/providers/kiro"
	"mote/backend/internal/feature/aihub/providers/qoder"
	"mote/backend/internal/feature/aihub/providers/trae"
	"mote/backend/internal/feature/aihub/providers/workbuddy"
)

const (
	agAuthContextSentinelKey       = antigravity.AuthContextSentinelKey
	agUserStatusSentinelKey        = antigravity.UserStatusSentinelKey
	agDesktopForceFileTokenEnv     = antigravity.DesktopForceFileTokenEnv
	agRequiredAICodeScope          = antigravity.RequiredAICodeScope
	agWinCredMaxPayloadBytes       = antigravity.WinCredMaxPayloadBytes
	agWinCredTooLargeErrCode       = antigravity.WinCredTooLargeErrCode
	envAntigravityOAuthClientID    = antigravity.EnvOAuthClientID
	envAntigravityOAuthClientSecret = antigravity.EnvOAuthClientSecret
	codexAuthErrReused             = codex.AuthErrReused
	codexAuthErrRevoked            = codex.AuthErrRevoked
	codexAuthErrTransient          = codex.AuthErrTransient
	codexCredStoreEphemeral        = codex.CredStoreEphemeral
	envCodexOAuthClientID          = codex.EnvOAuthClientID
	wbPkgActivity                  = workbuddy.PkgActivity
	wbPkgExtra                     = workbuddy.PkgExtra
	wbPkgFreeMon                   = workbuddy.PkgFreeMon
	wbPkgProMon                    = workbuddy.PkgProMon
	traeAuthCodeExchangePath       = trae.AuthCodeExchangePath
	traeAuthStoragePrefix          = trae.AuthStoragePrefix
	traeCheckinClaimPath           = trae.CheckinClaimPath
	traeCheckinStatusPath          = trae.CheckinStatusPath
	qoderCLIMachineFile            = qoder.CLIMachineFile
	agFallbackFileName             = antigravity.FallbackFileName
	agWinCredUser                  = antigravity.WinCredUser
	qoderCLIUserFile               = qoder.CLIUserFile
	kiroLocalAuthFileName          = kiro.LocalAuthFileName
	cursorKeyAccessToken           = cursor.KeyAccessToken
	aihubNamespace                 = model.AIHubNamespace
	aihubStateKeyV2                = model.AIHubStateKeyV2
)

type (
	persistedHubStateV4 = model.PersistedHubStateV4
	agGoogleAPIError    = antigravity.GoogleAPIError
	agTokenResponse     = antigravity.TokenResponse
	agyReleaseManifest  = antigravity.ReleaseManifest
	AgyCLIInstallStatus = antigravity.AgyCLIInstallStatus
	codexTokenBundle    = codex.TokenBundle
	codexWindowInfo     = codex.WindowInfo
	wbUpsertInput       = workbuddy.WBLocalSession
)

var (
	agCreateOAuthInfo                      = antigravity.CreateOAuthInfo
	agCreateUnifiedTopicEntry              = antigravity.CreateUnifiedTopicEntry
	agExtractRefreshTokenFromUnifiedOAuth  = antigravity.ExtractRefreshTokenFromUnified
	agExtractUserStatusEmail               = antigravity.ExtractUserStatusEmail
	agPrepareWinCredPayload                = antigravity.PrepareWinCredPayload
	agRemoveUnifiedTopicEntry              = antigravity.RemoveUnifiedTopicEntry
	extractAgyFromTarGz                    = antigravity.ExtractAgyFromTarGz
	isAgyInstallBusyPhase                  = antigravity.IsAgyInstallBusyPhase
	isSpuriousAGSubscriptionError          = antigravity.IsSpuriousSubscriptionError
	pbEncodeLenDelim                       = antigravity.PBEncodeLenDelim
	pbEncodeString                         = antigravity.PBEncodeString
	pbEncodeVarintField                    = antigravity.PBEncodeVarintField
	preservePreviousAGQuota                = antigravity.PreservePreviousQuota
	sanitizeAntigravityProjectMetadata     = antigravity.SanitizeProjectMetadata
	verifyAgyCLIProfileIdentity            = antigravity.VerifyAgyCLIProfileIdentity
	verifyFileSHA512                       = antigravity.VerifyFileSHA512
	classifyCodexAuthError                 = codex.ClassifyAuthError
	codexRemainingPct                      = codex.RemainingPct
	isCodexDirectKeyringStore              = codex.IsDirectKeyringStore
	parseCodexCredStoreMode                = codex.ParseCredStoreMode
	buildWBClientSession                   = workbuddy.BuildClientSession
	classifyWorkBuddyQuotaRefreshError     = workbuddy.ClassifyQuotaRefreshErr
	containsWBEncryptedWrapper             = workbuddy.ContainsEncryptedWrapper
	decodeWBSessionWithKey                 = workbuddy.DecodeSessionWithKey
	encodeWBSessionWithKey                 = workbuddy.EncodeSessionWithKey
	newWBOfficialKey                       = workbuddy.NewOfficialKey
	officialWorkBuddyNodeExecutable        = workbuddy.OfficialNodeExecutable
	traeByteCryptoDecrypt                  = trae.ByteCryptoDecrypt
	traeByteCryptoEncryptV1                = trae.ByteCryptoEncrypt
	encodeTraeCipherJSON                   = trae.EncodeCipherJSON
	parseTraeQuota                         = trae.ParseQuota
	traeGenerateDeviceKeyPair              = trae.GenerateDeviceKeyPair
	traeSignDeviceProof                    = trae.SignDeviceProof
	qoderPlatformMismatchErr               = qoder.PlatformMismatchErr
	qoderDecryptCLIBytes                   = qoder.DecryptCLIBytes
	qoderDecryptV10WithKey                 = qoder.DecryptV10WithKey
	parseQoderQuota                        = qoder.ParseQuota
	computeKiroClientIDHash                = kiro.ComputeClientIDHash
	decodeCursorWalletBalanceGRPCWeb       = cursor.DecodeWalletBalanceGRPCWeb
	parseCursorPollResponse                = cursor.ParsePollResponse
	parseCursorQuota                       = cursor.ParseQuota
	normalizeCursorAccessToken             = cursor.NormalizeAccessToken
	shouldAdoptLocalCodexSnapshot          = codex.ShouldAdoptLocalSnapshot
	validateAntigravitySwitchPreconditions = antigravity.ValidateSwitchPreconditions
	injectAntigravityStateDB               = antigravity.InjectStateDB
	workBuddyLogoutMarkerPath              = workbuddy.LogoutMarkerPath
	qoderEncryptCLIBytes                   = qoder.EncryptCLIBytes
	qoderEncryptV10WithKey                 = qoder.EncryptV10WithKey
	applyVSCodeFingerprint                 = fingerprint.ApplyVSCodeFingerprint
	applyCodexInstanceEnvFile              = fingerprint.ApplyCodexInstanceEnvFile
	applyQoderCLIMachineID                 = fingerprint.ApplyQoderCLIMachineID
	defaultAntigravitySmartRefreshSettings = model.DefaultAntigravitySmartRefreshSettings
	defaultStateV4                         = model.DefaultStateV4
	normalizeLoadedStateV4                 = model.NormalizeLoadedStateV4
	checkAntigravityOAuthScope             = model.CheckAntigravityOAuthScope
	defaultQuotaRefreshStrategySettings    = model.DefaultQuotaRefreshStrategySettings
	isPlatformAutoRefreshEnabled           = model.IsPlatformAutoRefreshEnabled
	isTimeInQuietHours                     = model.IsTimeInQuietHours
	allAIHubRefreshPlatforms               = model.AllAIHubRefreshPlatforms
)

func (r *Runtime) cursorStateDBPath() string { return r.providers.Cursor.StateDBPath() }
func (r *Runtime) kiroAuthTokenPath() string { return r.providers.Kiro.AuthTokenPath() }
func (r *Runtime) externalOAuthClientsPath() string {
	if strings.TrimSpace(r.paths.DataDir) == "" {
		return ""
	}
	return filepath.Join(r.paths.DataDir, oauth.OAuthClientsFileName)
}
func (r *Runtime) fetchAntigravityQuotaViaCLI(ctx context.Context, acc storedAntigravityAccount) (*antigravity.CLIQuotaOutcome, *antigravity.CLIQuotaError) {
	return r.providers.Antigravity.FetchQuotaViaCLI(ctx, acc)
}
func (r *Runtime) fetchCodexSubscriptionFallback(ctx context.Context, accessToken, chatgptAccountID string) codex.AccountCheckMeta {
	return r.providers.Codex.FetchSubscriptionFallback(ctx, accessToken, chatgptAccountID)
}
func (r *Runtime) fetchWorkBuddyResourceV59(ctx context.Context, access, uid, domain string) (map[string]any, error) {
	return r.providers.WorkBuddy.FetchResourceV59(ctx, access, uid, domain)
}
func (r *Runtime) importQoderTokens(ctx context.Context, text, ch string) (int, int, error) {
	return r.providers.Qoder.ImportTokens(ctx, text, ch)
}
func (r *Runtime) markAntigravityStaleError(ctx context.Context, accountID, errMsg string, errCode int, reason, validationURL string, reauth bool) {
	r.providers.Antigravity.MarkStaleError(ctx, accountID, errMsg, errCode, reason, validationURL, reauth)
}
func (r *Runtime) refreshAntigravityAccount(ctx context.Context, accountID string, force bool) error {
	return r.providers.Antigravity.RefreshAccount(ctx, accountID, force)
}
func (r *Runtime) refreshAntigravityToken(ctx context.Context, refreshToken string) (agTokenResponse, string, error) {
	return r.providers.Antigravity.RefreshToken(ctx, refreshToken)
}
func (r *Runtime) resolveAntigravityOAuthClient() (string, string, error) {
	return r.providers.Antigravity.ResolveOAuthClient()
}
func (r *Runtime) resolveCodexOAuthClientID(hintIDToken ...string) (string, error) {
	return r.providers.Codex.ResolveOAuthClientID(hintIDToken...)
}
func (r *Runtime) syncActiveCodexAccountBeforeSwitch(ctx context.Context) {
	r.providers.Codex.SyncActiveAccountBeforeSwitch(ctx)
}
func (r *Runtime) upsertAntigravityAccount(ctx context.Context, email, displayName string, tok agTokenResponse, reauthTargetID string) (storedAntigravityAccount, error) {
	return r.providers.Antigravity.UpsertAccount(ctx, email, displayName, tok, reauthTargetID)
}
func (r *Runtime) upsertCodexFromOAuthTokens(ctx context.Context, tokens codexTokenBundle, accountIDHint, reauthTargetID string) (storedCodexAccount, error) {
	return r.providers.Codex.UpsertFromOAuthTokens(ctx, tokens, accountIDHint, reauthTargetID)
}
func (r *Runtime) upsertWorkBuddyAccount(ctx context.Context, in wbUpsertInput) (storedWorkBuddyAccount, error) {
	return r.providers.WorkBuddy.UpsertAccount(ctx, in)
}
func (r *Runtime) validateAgyManifest(m agyReleaseManifest) (agyReleaseManifest, string, string) {
	return r.providers.Antigravity.ValidateAgyManifest(m)
}
func (r *Runtime) writeCodexCredStoreForSwitch(home, authPath, agePath string, merged map[string]any) ([]string, error) {
	return r.providers.Codex.WriteCredStoreForSwitch(home, authPath, agePath, merged)
}
func (r *Runtime) injectCursorStateDB(dbPath string, acc storedCursorAccount) error {
	return r.providers.Cursor.InjectStateDB(dbPath, acc)
}
func (r *Runtime) resolveEffectiveProxyForInstance(inst ManagedInstance) resolvedProxySpec {
	return r.proxySvc.ResolveEffectiveForInstance(inst)
}
func (r *Runtime) syncSafeUserEditorAssets(platformID, profileDir string) {
	r.fpSvc.SyncSafeUserEditorAssets(r.isolatedHost, platformID, profileDir)
}
func (r *Runtime) onAntigravityQuotaApplied(acc storedAntigravityAccount, prevQuota *AntigravityQuota, prevAnchorAtMs int64) {
	r.autoCoord.OnAntigravityQuotaApplied(acc, prevQuota, prevAnchorAtMs)
}
func (r *Runtime) evaluateAutoGuard(ctx context.Context, platformID string) {
	r.autoCoord.EvaluateAutoGuard(ctx, platformID)
}
func (r *Runtime) currentRefreshStrategy() QuotaRefreshStrategySettings {
	return r.autoCoord.CurrentRefreshStrategy()
}
