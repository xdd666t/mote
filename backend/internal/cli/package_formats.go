package cli

import (
	"archive/zip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func renderRPMSpec(version, goArch string) string {
	cleanVer := strings.TrimPrefix(strings.TrimSpace(version), "v")
	if cleanVer == "" {
		cleanVer = "0.1.0"
	}
	rpmArch := "x86_64"
	if goArch == "arm64" || goArch == "aarch64" {
		rpmArch = "aarch64"
	}
	return fmt.Sprintf(`%%define debug_package %%{nil}
%%define _build_id_links none
%%define __os_install_post %%{nil}
# TargetArch: %s (specified via rpmbuild --target %s-linux for cross-arch builds)
Name:           mote
Version:        %s
Release:        1%%{?dist}
Summary:        Mote 本地高权限全能硬核工具箱
License:        MIT
URL:            https://github.com/xdd666t/mote
AutoReqProv:    no
Requires:       gtk3, libsecret

%%description
Mote 跨平台 AI 账号额度管理、本地 MCP 自动化与系统工具桌面端。

%%install
mkdir -p %%{buildroot}/opt/mote
mkdir -p %%{buildroot}/usr/bin
mkdir -p %%{buildroot}/usr/share/applications
mkdir -p %%{buildroot}/usr/share/icons/hicolor/256x256/apps
cp -r %%{_sourcedir}/mote-payload/* %%{buildroot}/opt/mote/
chmod 0755 %%{buildroot}/opt/mote/mote %%{buildroot}/opt/mote/mote-cli
cat << 'EOF' > %%{buildroot}/usr/bin/mote
#!/bin/sh
exec /opt/mote/mote "$@"
EOF
cat << 'EOF' > %%{buildroot}/usr/bin/mote-cli
#!/bin/sh
exec /opt/mote/mote-cli "$@"
EOF
chmod 0755 %%{buildroot}/usr/bin/mote %%{buildroot}/usr/bin/mote-cli
cp %%{_sourcedir}/mote.desktop %%{buildroot}/usr/share/applications/mote.desktop
if [ -f %%{_sourcedir}/mote-payload/mote.png ]; then
  cp %%{_sourcedir}/mote-payload/mote.png %%{buildroot}/usr/share/icons/hicolor/256x256/apps/mote.png
fi

%%files
/opt/mote
/usr/bin/mote
/usr/bin/mote-cli
/usr/share/applications/mote.desktop
/usr/share/icons/hicolor/256x256/apps/mote.png
`, rpmArch, rpmArch, cleanVer)
}

// BuildLinuxRPM 构建 Fedora / openSUSE / RHEL .rpm 安装包（依赖 rpmbuild）。
func BuildLinuxRPM(repoRoot string, opts UnixBuildOptions) int {
	if code := BuildLinuxBin(repoRoot, opts); code != 0 {
		return code
	}
	arch := resolveBuildArch(opts.Arch, "amd64")
	version, _ := ReadVersionName(repoRoot)
	if strings.TrimSpace(version) == "" {
		version = "0.1.0"
	}
	rpmArch := "x86_64"
	if arch == "arm64" {
		rpmArch = "aarch64"
	}
	srcDir := filepath.Join(repoRoot, "dist", "linux-"+arch)
	topDir := filepath.Join(repoRoot, "dist", "rpmbuild-"+arch)
	_ = os.RemoveAll(topDir)
	defer os.RemoveAll(topDir)

	sourcesDir := filepath.Join(topDir, "SOURCES")
	payloadDir := filepath.Join(sourcesDir, "mote-payload")
	specsDir := filepath.Join(topDir, "SPECS")
	for _, d := range []string{payloadDir, specsDir, filepath.Join(topDir, "RPMS"), filepath.Join(topDir, "BUILD"), filepath.Join(topDir, "SRPMS")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			fmt.Fprintf(os.Stderr, "[linux build-rpm] 创建构建目录失败: %v\n", err)
			return 1
		}
	}
	if _, err := SyncDirIncremental(srcDir, payloadDir); err != nil {
		fmt.Fprintf(os.Stderr, "[linux build-rpm] 复制产物失败: %v\n", err)
		return 1
	}
	_ = os.WriteFile(filepath.Join(sourcesDir, "mote.desktop"), []byte(renderLinuxDesktopEntry("/usr/bin/mote")), 0o644)
	specPath := filepath.Join(specsDir, "mote.spec")
	if err := os.WriteFile(specPath, []byte(renderRPMSpec(version, arch)), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "[linux build-rpm] 写入 spec 文件失败: %v\n", err)
		return 1
	}

	rpmbuild, err := exec.LookPath("rpmbuild")
	if err != nil {
		fmt.Fprintf(os.Stderr, "[linux build-rpm] 未找到 rpmbuild（请安装 rpm 包后重试）\n")
		return 1
	}
	if err := RunStreaming(repoRoot, nil, rpmbuild, "-bb", "--target", rpmArch+"-linux", "--define", "_topdir "+topDir, specPath); err != nil {
		fmt.Fprintf(os.Stderr, "[linux build-rpm] rpmbuild 执行失败: %v\n", err)
		return 1
	}

	outDir := filepath.Join(repoRoot, "dist", "installer")
	_ = os.MkdirAll(outDir, 0o755)
	copied := 0
	_ = filepath.WalkDir(filepath.Join(topDir, "RPMS"), func(p string, d fs.DirEntry, wErr error) error {
		if wErr != nil || d.IsDir() || !strings.HasSuffix(p, ".rpm") {
			return nil
		}
		dst := filepath.Join(outDir, fmt.Sprintf("mote-%s-1.%s.rpm", strings.TrimPrefix(version, "v"), rpmArch))
		if cErr := CopyFile(p, dst); cErr == nil {
			fmt.Printf("[linux build-rpm] RPM 打包完成 -> %s\n", dst)
			copied++
		}
		return nil
	})
	if copied == 0 {
		fmt.Fprintln(os.Stderr, "[linux build-rpm] rpmbuild 未产出 .rpm 文件")
		return 1
	}
	return 0
}

func createPortableZip(srcDir, version, outZipPath string) error {
	if err := os.MkdirAll(filepath.Dir(outZipPath), 0o755); err != nil {
		return err
	}
	f, err := os.Create(outZipPath)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	defer zw.Close()

	prefix := fmt.Sprintf("Mote-%s-portable", strings.TrimPrefix(strings.TrimSpace(version), "v"))
	addFile := func(diskPath, archiveRel string) error {
		info, err := os.Stat(diskPath)
		if err != nil {
			return err
		}
		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		hdr.Name = filepath.ToSlash(filepath.Join(prefix, archiveRel))
		hdr.Method = zip.Deflate
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		rf, err := os.Open(diskPath)
		if err != nil {
			return err
		}
		defer rf.Close()
		_, err = io.Copy(w, rf)
		return err
	}

	for _, name := range []string{"Mote.exe", "mote-cli.exe"} {
		p := filepath.Join(srcDir, name)
		if fileExists(p) {
			if err := addFile(p, name); err != nil {
				return err
			}
		}
	}
	webDist := filepath.Join(srcDir, "web-dist")
	if err := filepath.WalkDir(webDist, func(p string, d fs.DirEntry, wErr error) error {
		if wErr != nil || d.IsDir() {
			return wErr
		}
		rel, err := filepath.Rel(srcDir, p)
		if err != nil {
			return err
		}
		return addFile(p, rel)
	}); err != nil {
		return err
	}

	readme := "Mote Windows 便携版使用说明\r\n\r\n1. 解压至任意可写目录后直接双击 Mote.exe 启动（无需管理员权限安装）。\r\n2. 伴生命令行工具 mote-cli.exe 位于同级目录，可加入 PATH 供脚本与 MCP Server 调用。\r\n3. 便携版数据默认存储在 %APPDATA%\\Mote，也可通过 `Mote.exe --data-dir .\\data` 完全便携隔离。\r\n"
	rw, err := zw.Create(prefix + "/README-便携版.txt")
	if err != nil {
		return err
	}
	_, err = io.WriteString(rw, readme)
	return err
}

// BuildWindowsPortable 打包免安装 Windows Portable ZIP（含 Mote.exe、mote-cli.exe 与 web-dist）。
func BuildWindowsPortable(repoRoot string, opts WindowsBuildOptions, skipBuild bool) int {
	if !skipBuild {
		if code := BuildWindowsExeWithOptions(repoRoot, opts); code != 0 {
			return code
		}
	}
	version, err := ReadVersionName(repoRoot)
	if err != nil || strings.TrimSpace(version) == "" {
		version = "0.1.0"
	}
	srcDir := filepath.Join(repoRoot, "dist", "windows")
	if !fileExists(filepath.Join(srcDir, "Mote.exe")) {
		fmt.Fprintf(os.Stderr, "[windows build-portable] 缺少 %s，请先执行 build-exe\n", filepath.Join(srcDir, "Mote.exe"))
		return 1
	}
	outPath := filepath.Join(repoRoot, "dist", "installer", fmt.Sprintf("Mote-%s-windows-amd64-portable.zip", strings.TrimPrefix(version, "v")))
	if err := createPortableZip(srcDir, version, outPath); err != nil {
		fmt.Fprintf(os.Stderr, "[windows build-portable] 打包 ZIP 失败: %v\n", err)
		return 1
	}
	hash, _ := Sha256File(outPath)
	fmt.Printf("[windows build-portable] 便携版打包完成 -> %s (SHA256=%s)\n", outPath, hash)
	return 0
}
