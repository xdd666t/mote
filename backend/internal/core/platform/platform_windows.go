//go:build windows

package platform

import (
	"os"
	"path/filepath"
)

// EngineInstallHints 返回 Windows 下常见本机已装开源工具的标准安装路径提示，便于零下载自动复用。
func EngineInstallHints(engineID string) []string {
	programFiles := os.Getenv("ProgramFiles")
	programFilesX86 := os.Getenv("ProgramFiles(x86)")
	localAppData := os.Getenv("LOCALAPPDATA")
	home := UserHomeDir()

	switch engineID {
	case "ffmpeg":
		return []string{
			filepath.Join(home, "scoop", "shims", "ffmpeg.exe"),
			filepath.Join(programFiles, "ffmpeg", "bin", "ffmpeg.exe"),
			`C:\ffmpeg\bin\ffmpeg.exe`,
		}
	case "7zz":
		return []string{
			filepath.Join(programFiles, "7-Zip", "7z.exe"),
			filepath.Join(programFilesX86, "7-Zip", "7z.exe"),
			filepath.Join(home, "scoop", "shims", "7z.exe"),
		}
	case "libreoffice":
		return []string{
			filepath.Join(programFiles, "LibreOffice", "program", "soffice.exe"),
			filepath.Join(programFilesX86, "LibreOffice", "program", "soffice.exe"),
		}
	case "pandoc":
		return []string{
			filepath.Join(localAppData, "Pandoc", "pandoc.exe"),
			filepath.Join(programFiles, "Pandoc", "pandoc.exe"),
		}
	case "ghostscript":
		return []string{
			filepath.Join(home, "scoop", "shims", "gswin64c.exe"),
		}
	case "exiftool":
		return []string{
			filepath.Join(home, "scoop", "shims", "exiftool.exe"),
			`C:\Tools\exiftool.exe`,
		}
	case "ripgrep":
		return []string{
			filepath.Join(home, "scoop", "shims", "rg.exe"),
			filepath.Join(home, ".cargo", "bin", "rg.exe"),
		}
	default:
		return nil
	}
}
