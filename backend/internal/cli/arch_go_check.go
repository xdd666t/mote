package cli

import (
	"bytes"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

const maxGoLines = 600

var forbiddenCorePersistenceTokens = []string{
	`"aihub.`,
	`"vision.`,
	`"doc.`,
	`"media.`,
	`"sysgeek.`,
}

func countPhysicalLines(raw []byte) int {
	if len(raw) == 0 {
		return 0
	}
	trimmed := bytes.TrimSuffix(raw, []byte("\n"))
	return bytes.Count(trimmed, []byte("\n")) + 1
}

// checkGoBoundariesAndLineCaps 执行后端 Go 全矩阵单向 DAG 边界、行数上限与 core 纯净度校验。
func checkGoBoundariesAndLineCaps(internalRoot string) []string {
	var errs []string
	fset := token.NewFileSet()
	_ = filepath.WalkDir(internalRoot, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") {
			return nil
		}
		rel, _ := filepath.Rel(internalRoot, p)
		slashRel := filepath.ToSlash(rel)
		isTest := strings.HasSuffix(slashRel, "_test.go")

		raw, readErr := os.ReadFile(p)
		if readErr != nil {
			return nil
		}
		if !isTest {
			lines := countPhysicalLines(raw)
			if lines > maxGoLines {
				errs = append(errs, fmt.Sprintf("Go 单文件超行数上限 (%d > %d): %s", lines, maxGoLines, slashRel))
			}
			// core/persistence 严禁硬编码独立业务工坊键或迁移私货
			if strings.HasPrefix(slashRel, "core/persistence/") && slashRel != "core/persistence/operation_trace.go" {
				text := string(raw)
				for _, tok := range forbiddenCorePersistenceTokens {
					if strings.Contains(text, tok) {
						errs = append(errs, fmt.Sprintf("core/persistence 禁止硬编码业务工坊轨迹键 (%s 含 %s)", slashRel, tok))
					}
				}
			}
		}

		astFile, parseErr := parser.ParseFile(fset, p, raw, parser.ImportsOnly)
		if parseErr != nil {
			errs = append(errs, fmt.Sprintf("解析 Go 文件失败 (%s): %v", slashRel, parseErr))
			return nil
		}
		for _, imp := range astFile.Imports {
			impPath := strings.Trim(imp.Path.Value, `"`)
			errs = append(errs, validateGoImport(slashRel, impPath, isTest)...)
		}
		return nil
	})
	return errs
}

func validateGoImport(slashRel, impPath string, isTest bool) []string {
	var errs []string

	switch {
	case strings.HasPrefix(slashRel, "core/"):
		if strings.Contains(impPath, "mote/backend/internal/feature/") ||
			strings.Contains(impPath, "mote/backend/internal/app/") ||
			strings.Contains(impPath, "mote/backend/internal/desktophost") ||
			impPath == "github.com/egoist/mygo" {
			errs = append(errs, fmt.Sprintf("core/ 禁止向上依赖 (%s -> %s)", slashRel, impPath))
		}

	case strings.HasPrefix(slashRel, "feature/"):
		parts := strings.Split(slashRel, "/")
		selfFeature := parts[1]
		if impPath == "github.com/egoist/mygo" || strings.Contains(impPath, "mote/backend/internal/desktophost") {
			errs = append(errs, fmt.Sprintf("feature/ 禁止依赖桌面 GUI 宿主 (%s -> %s)", slashRel, impPath))
		}
		if strings.HasPrefix(impPath, "mote/backend/internal/app/") {
			errs = append(errs, fmt.Sprintf("feature/ 禁止反向依赖 app/ 装配层 (%s -> %s)", slashRel, impPath))
		}
		if impPath == "os/exec" && !isTest {
			errs = append(errs, fmt.Sprintf("feature/ 禁止绕过 core/process 直接导入 os/exec (%s)", slashRel))
		}
		if strings.HasPrefix(impPath, "mote/backend/internal/feature/") {
			targetFeat := strings.Split(strings.TrimPrefix(impPath, "mote/backend/internal/feature/"), "/")[0]
			if targetFeat != selfFeature {
				errs = append(errs, fmt.Sprintf("禁止 feature 横向互引 (%s -> %s)", slashRel, impPath))
			}
		}

	case strings.HasPrefix(slashRel, "app/desktopipc/"):
		if strings.HasPrefix(impPath, "mote/backend/internal/feature/") ||
			strings.HasPrefix(impPath, "mote/backend/internal/desktophost") ||
			impPath == "github.com/egoist/mygo" {
			errs = append(errs, fmt.Sprintf("app/desktopipc 禁止依赖 feature 或 desktophost (%s -> %s)", slashRel, impPath))
		}

	case strings.HasPrefix(slashRel, "app/background/"):
		if strings.HasPrefix(impPath, "mote/backend/internal/desktophost") || impPath == "github.com/egoist/mygo" {
			errs = append(errs, fmt.Sprintf("app/background 禁止依赖 desktophost 或 mygo (%s -> %s)", slashRel, impPath))
		}

	case strings.HasPrefix(slashRel, "desktophost/"):
		if strings.HasPrefix(impPath, "mote/backend/internal/feature/") {
			errs = append(errs, fmt.Sprintf("desktophost/ 禁止直接依赖 feature/*，必须经 core/contract 倒置接口 (%s -> %s)", slashRel, impPath))
		}
	}

	return errs
}
