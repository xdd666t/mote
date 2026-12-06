package oauth

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"mote/backend/internal/feature/aihub/store"
)

const (
	OAuthClientsFileName     = "oauth_clients.json"
	OAuthDiscoveryStorageKey = "aihub_oauth_discovery_v1"
)

type ExternalOAuthClientsFile struct {
	Antigravity struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
	} `json:"antigravity"`
	Codex struct {
		ClientID string `json:"client_id"`
	} `json:"codex"`
}

type CachedOAuthDiscoveryDoc struct {
	AGClientIDSealed     string `json:"agClientIdSealed,omitempty"`
	AGClientSecretSealed string `json:"agClientSecretSealed,omitempty"`
	AGSourcePath         string `json:"agSourcePath,omitempty"`
	AGSourceSize         int64  `json:"agSourceSize,omitempty"`
	AGSourceModUnix      int64  `json:"agSourceModUnix,omitempty"`
	CodexClientIDSealed  string `json:"codexClientIdSealed,omitempty"`
	CodexSourcePath      string `json:"codexSourcePath,omitempty"`
	CodexSourceSize      int64  `json:"codexSourceSize,omitempty"`
	CodexSourceModUnix   int64  `json:"codexSourceModUnix,omitempty"`
}

func ReadExternalOAuthClientsFile(dataDir string) (ExternalOAuthClientsFile, bool) {
	if strings.TrimSpace(dataDir) == "" {
		return ExternalOAuthClientsFile{}, false
	}
	raw, err := os.ReadFile(filepath.Join(dataDir, OAuthClientsFileName))
	if err != nil || len(raw) == 0 {
		return ExternalOAuthClientsFile{}, false
	}
	var doc ExternalOAuthClientsFile
	if json.Unmarshal(raw, &doc) != nil {
		return ExternalOAuthClientsFile{}, false
	}
	return doc, true
}

func LoadDiscoveryCacheDoc(repo *store.Repository) (CachedOAuthDiscoveryDoc, bool) {
	if repo == nil {
		return CachedOAuthDiscoveryDoc{}, false
	}
	raw, ok, err := repo.GetRawDocument(context.Background(), OAuthDiscoveryStorageKey)
	if err != nil || !ok || strings.TrimSpace(raw) == "" {
		return CachedOAuthDiscoveryDoc{}, false
	}
	var doc CachedOAuthDiscoveryDoc
	if json.Unmarshal([]byte(raw), &doc) != nil {
		return CachedOAuthDiscoveryDoc{}, false
	}
	return doc, true
}

func SaveDiscoveryCacheDoc(repo *store.Repository, doc CachedOAuthDiscoveryDoc) {
	if repo == nil {
		return
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return
	}
	_ = repo.PutRawDocument(context.Background(), OAuthDiscoveryStorageKey, string(raw))
}
