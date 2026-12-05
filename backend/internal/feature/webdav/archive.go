package webdav

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/persistence"
)

const (
	webdavManifestFormat   = "mote-webdav-sync-v1"
	webdavBundleFormat     = "mote-sync-bundle-v1"
	webdavEnvelopeFormat   = "mote-encrypted-backup-v1"
	manifestEntryName      = "manifest.json"
	encryptedPayloadEntry  = "payload.mote.enc.json"
	maxArchiveEntries      = 32
	maxArchiveEntryBytes   = 32 * 1024 * 1024
	maxArchiveTotalBytes   = 64 * 1024 * 1024
)

type encryptedEnvelope struct {
	Format     string `json:"format"`
	KDF        string `json:"kdf"`
	Cipher     string `json:"cipher"`
	Iterations int    `json:"iterations"`
	Salt       string `json:"salt"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
	ExportedAt string `json:"exportedAt"`
}

var volatileFingerprintKeys = map[string]struct{}{
	"quota":           {},
	"lastRefreshedAt": {},
	"lastUsedAt":      {},
	"lastSwitchedAt":  {},
	"lastRunAt":       {},
	"lastStatus":      {},
	"lastSummary":     {},
}

func stripVolatileFields(v any) any {
	switch typed := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for k, val := range typed {
			if _, skip := volatileFingerprintKeys[k]; skip {
				continue
			}
			out[k] = stripVolatileFields(val)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, el := range typed {
			out[i] = stripVolatileFields(el)
		}
		return out
	default:
		return v
	}
}

// ComputePortableFingerprint 对核心可移植数据做去噪规范化并计算 SHA-256 指纹，用于 24h 自动同步去重跳过。
func ComputePortableFingerprint(data PortableData) (string, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	var generic any
	if err = json.Unmarshal(raw, &generic); err != nil {
		return "", err
	}
	cleaned := stripVolatileFields(generic)
	canonical, err := json.Marshal(cleaned)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:]), nil
}

// PackEncryptedArchive 将脱敏 Manifest 与 PBKDF2+AES-256-GCM 密文载荷封装为受控 .enc.zip 归档字节。
func PackEncryptedArchive(bundle SyncBundle, stats ManifestStats, passphrase string) ([]byte, error) {
	if strings.TrimSpace(passphrase) == "" {
		return nil, errors.New("未设置同步加密主密码，拒绝上传未加密云端备份")
	}
	if bundle.Format == "" {
		bundle.Format = webdavBundleFormat
	}
	if bundle.Version == "" {
		bundle.Version = foundation.AppVersion()
	}
	plainBytes, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		return nil, err
	}
	salt, nonce, ct, iters, encErr := persistence.EncryptWithPassphrase(passphrase, plainBytes)
	if encErr != nil {
		return nil, encErr
	}

	env := encryptedEnvelope{
		Format:     webdavEnvelopeFormat,
		KDF:        "PBKDF2-SHA256",
		Cipher:     "AES-256-GCM",
		Iterations: iters,
		Salt:       salt,
		Nonce:      nonce,
		Ciphertext: ct,
		ExportedAt: bundle.ExportedAt,
	}
	envBytes, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return nil, err
	}

	manifest := Manifest{
		Format:      webdavManifestFormat,
		AppVersion:  bundle.Version,
		CreatedAt:   bundle.ExportedAt,
		CreatedAtMs: bundle.ExportedMs,
		DeviceName:  bundle.DeviceName,
		Encrypted:   true,
		KDF:         "PBKDF2-SHA256",
		Cipher:      "AES-256-GCM",
		Iterations:  iters,
		Fingerprint: bundle.Fingerprint,
		Stats:       stats,
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	mw, err := zw.CreateHeader(&zip.FileHeader{
		Name:     manifestEntryName,
		Method:   zip.Deflate,
		Modified: time.UnixMilli(bundle.ExportedMs),
	})
	if err != nil {
		_ = zw.Close()
		return nil, err
	}
	if _, err = mw.Write(manifestBytes); err != nil {
		_ = zw.Close()
		return nil, err
	}

	pw, err := zw.CreateHeader(&zip.FileHeader{
		Name:     encryptedPayloadEntry,
		Method:   zip.Deflate,
		Modified: time.UnixMilli(bundle.ExportedMs),
	})
	if err != nil {
		_ = zw.Close()
		return nil, err
	}
	if _, err = pw.Write(envBytes); err != nil {
		_ = zw.Close()
		return nil, err
	}
	if err = zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// InspectArchive 安全校验 ZIP 结构（防 Zip-Slip / Zip-Bomb），免密读取脱敏 Manifest 并提取加密信封。
func InspectArchive(zipBytes []byte) (Manifest, []byte, error) {
	if int64(len(zipBytes)) == 0 {
		return Manifest{}, nil, errors.New("备份归档内容为空")
	}
	if int64(len(zipBytes)) > maxArchiveTotalBytes {
		return Manifest{}, nil, errors.New("备份归档超出安全大小上限 (64 MB)")
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return Manifest{}, nil, fmt.Errorf("备份压缩包损坏或格式非法: %w", err)
	}
	if len(zr.File) > maxArchiveEntries {
		return Manifest{}, nil, errors.New("备份压缩包条目数超出安全上限")
	}

	var (
		manifestRaw []byte
		envRaw      []byte
		totalRead   int64
	)
	for _, f := range zr.File {
		cleanName := filepath.ToSlash(filepath.Clean(f.Name))
		if strings.HasPrefix(cleanName, "/") || strings.HasPrefix(cleanName, "..") || strings.Contains(cleanName, "/..") {
			return Manifest{}, nil, fmt.Errorf("检测到非法归档路径: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			continue
		}
		if cleanName != manifestEntryName && cleanName != encryptedPayloadEntry {
			continue
		}
		rc, openErr := f.Open()
		if openErr != nil {
			return Manifest{}, nil, openErr
		}
		data, readErr := io.ReadAll(io.LimitReader(rc, maxArchiveEntryBytes+1))
		_ = rc.Close()
		if readErr != nil {
			return Manifest{}, nil, readErr
		}
		if int64(len(data)) > maxArchiveEntryBytes {
			return Manifest{}, nil, fmt.Errorf("归档条目超出单文件上限: %s", cleanName)
		}
		totalRead += int64(len(data))
		if totalRead > maxArchiveTotalBytes {
			return Manifest{}, nil, errors.New("归档解压总大小超出安全上限")
		}
		if cleanName == manifestEntryName {
			manifestRaw = data
		} else if cleanName == encryptedPayloadEntry {
			envRaw = data
		}
	}

	if len(manifestRaw) == 0 || len(envRaw) == 0 {
		return Manifest{}, nil, errors.New("归档缺少 manifest.json 或加密载荷")
	}
	var man Manifest
	if err = json.Unmarshal(manifestRaw, &man); err != nil {
		return Manifest{}, nil, fmt.Errorf("解析 manifest.json 失败: %w", err)
	}
	if man.Format != webdavManifestFormat {
		return Manifest{}, nil, fmt.Errorf("不支持的云端快照格式: %s", man.Format)
	}
	return man, envRaw, nil
}

// DecryptArchivePayload 用主密码解密归档密文载荷并还原 SyncBundle。
func DecryptArchivePayload(envRaw []byte, passphrase string) (SyncBundle, error) {
	if strings.TrimSpace(passphrase) == "" {
		return SyncBundle{}, errors.New("请输入解密主密码")
	}
	var env encryptedEnvelope
	if err := json.Unmarshal(envRaw, &env); err != nil {
		return SyncBundle{}, fmt.Errorf("解析加密信封失败: %w", err)
	}
	if env.Format != webdavEnvelopeFormat {
		return SyncBundle{}, fmt.Errorf("不支持的加密信封格式: %s", env.Format)
	}
	plain, err := persistence.DecryptWithPassphrase(passphrase, env.Salt, env.Nonce, env.Ciphertext, env.Iterations)
	if err != nil {
		return SyncBundle{}, errors.New("同步主密码错误或密文已损坏，解密失败")
	}
	var bundle SyncBundle
	if err = json.Unmarshal(plain, &bundle); err != nil {
		return SyncBundle{}, fmt.Errorf("解析同步数据包失败: %w", err)
	}
	return bundle, nil
}
