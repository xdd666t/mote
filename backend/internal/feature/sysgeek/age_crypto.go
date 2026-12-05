package sysgeek

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"filippo.io/age"
)

type AgeCryptoResult struct {
	InputPath  string `json:"inputPath"`
	OutputPath string `json:"outputPath"`
	Mode       string `json:"mode"` // "encrypt" | "decrypt"
	AfterBytes int64  `json:"afterBytes"`
}

// EncryptFileAge 使用权威开源库 filippo.io/age (Scrypt 口令流式加密) 加密任意本地文件。
func EncryptFileAge(inputPath, outputPath, passphrase string) (AgeCryptoResult, error) {
	cleanIn := filepath.Clean(strings.TrimSpace(inputPath))
	if strings.TrimSpace(passphrase) == "" {
		return AgeCryptoResult{}, fmt.Errorf("加密口令不能为空")
	}
	inFile, err := os.Open(cleanIn)
	if err != nil {
		return AgeCryptoResult{}, fmt.Errorf("无法打开源文件: %w", err)
	}
	defer inFile.Close()

	outPath := strings.TrimSpace(outputPath)
	if outPath == "" {
		outPath = cleanIn + ".age"
	}
	recipient, err := age.NewScryptRecipient(passphrase)
	if err != nil {
		return AgeCryptoResult{}, err
	}

	tmpOut, err := os.CreateTemp(filepath.Dir(outPath), ".mote-age-*.tmp")
	if err != nil {
		return AgeCryptoResult{}, err
	}
	tmpPath := tmpOut.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	ageWriter, err := age.Encrypt(tmpOut, recipient)
	if err != nil {
		_ = tmpOut.Close()
		return AgeCryptoResult{}, err
	}
	if _, err = io.Copy(ageWriter, inFile); err != nil {
		_ = ageWriter.Close()
		_ = tmpOut.Close()
		return AgeCryptoResult{}, err
	}
	if err = ageWriter.Close(); err != nil {
		_ = tmpOut.Close()
		return AgeCryptoResult{}, err
	}
	if err = tmpOut.Sync(); err != nil {
		_ = tmpOut.Close()
		return AgeCryptoResult{}, err
	}
	if err = tmpOut.Close(); err != nil {
		return AgeCryptoResult{}, err
	}
	if err = os.Rename(tmpPath, outPath); err != nil {
		return AgeCryptoResult{}, err
	}
	cleanup = false

	info, _ := os.Stat(outPath)
	var sz int64
	if info != nil {
		sz = info.Size()
	}
	return AgeCryptoResult{
		InputPath:  cleanIn,
		OutputPath: outPath,
		Mode:       "encrypt",
		AfterBytes: sz,
	}, nil
}

// DecryptFileAge 使用 filippo.io/age 流式解密 .age 密文文件。
func DecryptFileAge(inputPath, outputPath, passphrase string) (AgeCryptoResult, error) {
	cleanIn := filepath.Clean(strings.TrimSpace(inputPath))
	if strings.TrimSpace(passphrase) == "" {
		return AgeCryptoResult{}, fmt.Errorf("解密口令不能为空")
	}
	inFile, err := os.Open(cleanIn)
	if err != nil {
		return AgeCryptoResult{}, fmt.Errorf("无法打开密文文件: %w", err)
	}
	defer inFile.Close()

	identity, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		return AgeCryptoResult{}, err
	}
	ageReader, err := age.Decrypt(inFile, identity)
	if err != nil {
		return AgeCryptoResult{}, fmt.Errorf("解密失败（口令错误或文件损坏）: %w", err)
	}

	outPath := strings.TrimSpace(outputPath)
	if outPath == "" {
		if strings.HasSuffix(strings.ToLower(cleanIn), ".age") {
			outPath = cleanIn[:len(cleanIn)-4]
		} else {
			outPath = cleanIn + ".decrypted"
		}
	}

	tmpOut, err := os.CreateTemp(filepath.Dir(outPath), ".mote-age-dec-*.tmp")
	if err != nil {
		return AgeCryptoResult{}, err
	}
	tmpPath := tmpOut.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err = io.Copy(tmpOut, ageReader); err != nil {
		_ = tmpOut.Close()
		return AgeCryptoResult{}, fmt.Errorf("读取解密流失败（口令错误或文件损坏）: %w", err)
	}
	if err = tmpOut.Sync(); err != nil {
		_ = tmpOut.Close()
		return AgeCryptoResult{}, err
	}
	if err = tmpOut.Close(); err != nil {
		return AgeCryptoResult{}, err
	}
	if err = os.Rename(tmpPath, outPath); err != nil {
		return AgeCryptoResult{}, err
	}
	cleanup = false

	info, _ := os.Stat(outPath)
	var sz int64
	if info != nil {
		sz = info.Size()
	}
	return AgeCryptoResult{
		InputPath:  cleanIn,
		OutputPath: outPath,
		Mode:       "decrypt",
		AfterBytes: sz,
	}, nil
}
