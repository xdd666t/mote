package sysgeek

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type RenamePreviewItem struct {
	OldPath  string `json:"oldPath"`
	OldName  string `json:"oldName"`
	NewName  string `json:"newName"`
	Changed  bool   `json:"changed"`
	Conflict bool   `json:"conflict"`
}

type RenamePlanRequest struct {
	DirPath     string `json:"dirPath"`
	FindPattern string `json:"findPattern"`
	ReplaceWith string `json:"replaceWith"`
	UseRegex    bool   `json:"useRegex"`
	Prefix      string `json:"prefix"`
	Suffix      string `json:"suffix"`
	AddSequence bool   `json:"addSequence"`
	CaseMode    string `json:"caseMode,omitempty"`   // "keep" | "lower" | "upper"
	ReplaceExt  string `json:"replaceExt,omitempty"` // e.g. ".jpg"
}

type DuplicateGroup struct {
	Hash      string   `json:"hash"`
	SizeBytes int64    `json:"sizeBytes"`
	Paths     []string `json:"paths"`
}

type DedupScanResult struct {
	RootDir          string           `json:"rootDir"`
	ScannedFiles     int              `json:"scannedFiles"`
	DuplicateGroups  []DuplicateGroup `json:"duplicateGroups"`
	ReclaimableBytes int64            `json:"reclaimableBytes"`
	ElapsedMs        int64            `json:"elapsedMs"`
}

type LANShareStatus struct {
	Running    bool   `json:"running"`
	ShareDir   string `json:"shareDir"`
	URL        string `json:"url"`
	PinCode    string `json:"pinCode"`
	AllowUp    bool   `json:"allowUpload"`
	FileCount  int    `json:"fileCount"`
	SharedText string `json:"sharedText"`
}

// PreviewBatchRename 扫描目录并实时预览正则/模板重命名差异与冲突校验。
func PreviewBatchRename(req RenamePlanRequest) ([]RenamePreviewItem, error) {
	dir := filepath.Clean(strings.TrimSpace(req.DirPath))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("读取目录失败: %w", err)
	}
	var re *regexp.Regexp
	if req.UseRegex && req.FindPattern != "" {
		re, err = regexp.Compile(req.FindPattern)
		if err != nil {
			return nil, fmt.Errorf("正则表达式无效: %w", err)
		}
	}

	items := make([]RenamePreviewItem, 0, len(entries))
	nameCount := make(map[string]int)
	seq := 1
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		oldName := ent.Name()
		ext := filepath.Ext(oldName)
		stem := strings.TrimSuffix(oldName, ext)

		nextStem := stem
		if req.FindPattern != "" {
			if re != nil {
				nextStem = re.ReplaceAllString(nextStem, req.ReplaceWith)
			} else {
				nextStem = strings.ReplaceAll(nextStem, req.FindPattern, req.ReplaceWith)
			}
		}
		if req.Prefix != "" {
			nextStem = req.Prefix + nextStem
		}
		if req.Suffix != "" {
			nextStem = nextStem + req.Suffix
		}
		if req.AddSequence {
			nextStem = fmt.Sprintf("%s_%03d", nextStem, seq)
			seq++
		}
		switch strings.ToLower(strings.TrimSpace(req.CaseMode)) {
		case "lower":
			nextStem = strings.ToLower(nextStem)
		case "upper":
			nextStem = strings.ToUpper(nextStem)
		}
		targetExt := ext
		if replExt := strings.TrimSpace(req.ReplaceExt); replExt != "" {
			if !strings.HasPrefix(replExt, ".") {
				replExt = "." + replExt
			}
			targetExt = replExt
		}
		newName := nextStem + targetExt
		nameCount[strings.ToLower(newName)]++
		items = append(items, RenamePreviewItem{
			OldPath: filepath.Join(dir, oldName),
			OldName: oldName,
			NewName: newName,
			Changed: newName != oldName,
		})
	}
	for i := range items {
		if nameCount[strings.ToLower(items[i].NewName)] > 1 {
			items[i].Conflict = true
		}
	}
	return items, nil
}

// ScanDuplicates 两阶段闪电重复文件扫描（文件大小分组 -> 完整 SHA-256 精确零误判）。
func ScanDuplicates(ctx context.Context, rootDir string, minSizeBytes int64) (DedupScanResult, error) {
	t0 := time.Now()
	cleanRoot := filepath.Clean(strings.TrimSpace(rootDir))
	info, err := os.Stat(cleanRoot)
	if err != nil || !info.IsDir() {
		return DedupScanResult{}, fmt.Errorf("扫描目录不存在: %s", cleanRoot)
	}
	if minSizeBytes < 1 {
		minSizeBytes = 1024
	}

	bySize := make(map[int64][]string)
	scanned := 0
	_ = filepath.WalkDir(cleanRoot, func(p string, d os.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "node_modules" || name == "$RECYCLE.BIN" {
				return filepath.SkipDir
			}
			return nil
		}
		fi, statErr := d.Info()
		if statErr != nil || !fi.Mode().IsRegular() {
			return nil
		}
		scanned++
		if fi.Size() >= minSizeBytes {
			bySize[fi.Size()] = append(bySize[fi.Size()], p)
		}
		return nil
	})

	groups := make([]DuplicateGroup, 0)
	var reclaimable int64
	for sz, paths := range bySize {
		if len(paths) < 2 {
			continue
		}
		byHash := make(map[string][]string)
		for _, p := range paths {
			if ctx.Err() != nil {
				break
			}
			h, hErr := sha256File(p)
			if hErr == nil {
				byHash[h] = append(byHash[h], p)
			}
		}
		for h, dupPaths := range byHash {
			if len(dupPaths) >= 2 {
				sort.Strings(dupPaths)
				groups = append(groups, DuplicateGroup{
					Hash:      h[:16],
					SizeBytes: sz,
					Paths:     dupPaths,
				})
				reclaimable += sz * int64(len(dupPaths)-1)
			}
		}
	}
	sort.Slice(groups, func(i, j int) bool {
		return groups[i].SizeBytes*int64(len(groups[i].Paths)-1) > groups[j].SizeBytes*int64(len(groups[j].Paths)-1)
	})

	return DedupScanResult{
		RootDir:          cleanRoot,
		ScannedFiles:     scanned,
		DuplicateGroups:  groups,
		ReclaimableBytes: reclaimable,
		ElapsedMs:        time.Since(t0).Milliseconds(),
	}, nil
}

func sha256File(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// lanShareServer 零云端局域网 HTTP 扫码互传服务（带一次性 6 位访问码 + 手机电脑双向文本剪切板）。
type lanShareServer struct {
	mu         sync.Mutex
	server     *http.Server
	running    bool
	shareDir   string
	url        string
	pinCode    string
	allowUp    bool
	sharedText string
}

func (l *lanShareServer) Start(shareDir string, port int, allowUpload bool) (LANShareStatus, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.running {
		return l.statusLocked(), nil
	}
	cleanDir := filepath.Clean(strings.TrimSpace(shareDir))
	info, err := os.Stat(cleanDir)
	if err != nil || !info.IsDir() {
		return LANShareStatus{}, fmt.Errorf("共享目录不存在: %s", cleanDir)
	}
	if port <= 0 || port > 65535 {
		port = 19090
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", port))
	if err != nil {
		ln, err = net.Listen("tcp", "0.0.0.0:0")
		if err != nil {
			return LANShareStatus{}, err
		}
	}

	actualPort := ln.Addr().(*net.TCPAddr).Port
	pin := randomSixDigitPin()
	lanIP := detectLANIPv4()

	l.shareDir = cleanDir
	l.pinCode = pin
	l.allowUp = allowUpload
	l.url = fmt.Sprintf("http://%s:%d/?pin=%s", lanIP, actualPort, pin)
	l.running = true

	mux := http.NewServeMux()
	mux.HandleFunc("/", l.handleIndex)
	mux.HandleFunc("/dl/", l.handleDownload)
	mux.HandleFunc("/upload", l.handleUpload)
	mux.HandleFunc("/api/text", l.handleTextSync)

	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 15 * time.Second}
	l.server = srv
	go func() {
		_ = srv.Serve(ln)
	}()
	return l.statusLocked(), nil
}

func (l *lanShareServer) Stop(ctx context.Context) LANShareStatus {
	l.mu.Lock()
	srv := l.server
	l.server = nil
	l.running = false
	l.mu.Unlock()
	if srv != nil {
		srv.SetKeepAlivesEnabled(false)
		_ = srv.Shutdown(ctx)
	}
	return l.Status()
}

func (l *lanShareServer) Status() LANShareStatus {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.statusLocked()
}

func (l *lanShareServer) statusLocked() LANShareStatus {
	cnt := 0
	if l.shareDir != "" {
		if ents, err := os.ReadDir(l.shareDir); err == nil {
			for _, e := range ents {
				if !e.IsDir() {
					cnt++
				}
			}
		}
	}
	return LANShareStatus{
		Running:    l.running,
		ShareDir:   l.shareDir,
		URL:        l.url,
		PinCode:    l.pinCode,
		AllowUp:    l.allowUp,
		FileCount:  cnt,
		SharedText: l.sharedText,
	}
}

func (l *lanShareServer) SetSharedText(text string) LANShareStatus {
	l.mu.Lock()
	l.sharedText = text
	st := l.statusLocked()
	l.mu.Unlock()
	return st
}

func (l *lanShareServer) handleTextSync(w http.ResponseWriter, r *http.Request) {
	if !l.verifyPin(r) {
		http.Error(w, "401 Unauthorized", http.StatusUnauthorized)
		return
	}
	if r.Method == http.MethodPost {
		raw, _ := io.ReadAll(io.LimitReader(r.Body, 512*1024))
		l.mu.Lock()
		l.sharedText = string(raw)
		l.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
		return
	}
	l.mu.Lock()
	txt := l.sharedText
	l.mu.Unlock()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(txt))
}

func (l *lanShareServer) verifyPin(r *http.Request) bool {
	l.mu.Lock()
	expected := l.pinCode
	l.mu.Unlock()
	return r.URL.Query().Get("pin") == expected || r.Header.Get("X-Mote-Pin") == expected
}

func (l *lanShareServer) handleIndex(w http.ResponseWriter, r *http.Request) {
	if !l.verifyPin(r) {
		http.Error(w, "401 Invalid Mote PIN", http.StatusUnauthorized)
		return
	}
	l.mu.Lock()
	dir, pin, allowUp, sharedText := l.shareDir, l.pinCode, l.allowUp, l.sharedText
	l.mu.Unlock()

	entries, _ := os.ReadDir(dir)
	var listHTML strings.Builder
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		sz := ""
		if fi, err := e.Info(); err == nil {
			sz = fmt.Sprintf(" <small style='color:#64748b'>(%d KB)</small>", (fi.Size()+1023)/1024)
		}
		listHTML.WriteString(fmt.Sprintf(`<li><a href="/dl/%s?pin=%s" download>%s</a>%s</li>`, html.EscapeString(name), pin, html.EscapeString(name), sz))
	}
	uploadBlock := ""
	if allowUp {
		uploadBlock = fmt.Sprintf(`<div class="card"><h3>上传文件到电脑（支持多选）</h3><input id="f" type="file" multiple /><button id="upBtn" onclick="doUp()">开始上传</button><div id="prog" style="margin-top:8px;font-size:12px;color:#2563eb"></div></div><script>function doUp(){const fs=document.getElementById('f').files;if(!fs.length)return;let i=0;function next(){if(i>=fs.length){location.reload();return;}const fd=new FormData();fd.append('file',fs[i]);const x=new XMLHttpRequest();x.upload.onprogress=e=>{if(e.lengthComputable)document.getElementById('prog').textContent='上传 '+(i+1)+'/'+fs.length+': '+Math.round(e.loaded/e.total*100)+'%%';};x.onload=()=>{i++;next();};x.open('POST','/upload?pin=%s');x.send(fd);}next();}</script>`, pin)
	}
	textBlock := fmt.Sprintf(`<div class="card"><h3>电脑 ↔ 手机文本快传</h3><textarea id="txt" rows="3" style="width:100%%;box-sizing:border-box;padding:8px;border:1px solid #cbd5e1;border-radius:8px">%s</textarea><div style="margin-top:8px;display:flex;gap:8px"><button onclick="sendTxt()">发送到电脑</button><button onclick="copyTxt()">复制文本</button></div></div><script>function sendTxt(){fetch('/api/text?pin=%s',{method:'POST',body:document.getElementById('txt').value}).then(()=>alert('已同步到电脑'));}function copyTxt(){navigator.clipboard?.writeText(document.getElementById('txt').value);}</script>`, html.EscapeString(sharedText), pin)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = fmt.Fprintf(w, `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Mote 局域网快传</title><style>body{font-family:-apple-system,sans-serif;max-width:680px;margin:18px auto;padding:0 14px;background:#f4f6fa;color:#111827}.card{margin:12px 0;padding:14px;background:#fff;border:1px solid #e2e8f0;border-radius:12px}h2,h3{margin:0 0 10px}ul{padding-left:18px}li{margin:8px 0}a{color:#2563eb;text-decoration:none}button{background:#2563eb;color:#fff;border:none;padding:7px 14px;border-radius:8px;cursor:pointer}</style></head><body><h2>Mote 局域网零云端快传</h2>%s%s<div class="card"><h3>电脑共享目录文件</h3><ul>%s</ul></div></body></html>`, textBlock, uploadBlock, listHTML.String())
}

func (l *lanShareServer) handleDownload(w http.ResponseWriter, r *http.Request) {
	if !l.verifyPin(r) {
		http.Error(w, "401 Unauthorized", http.StatusUnauthorized)
		return
	}
	name := filepath.Base(strings.TrimPrefix(r.URL.Path, "/dl/"))
	l.mu.Lock()
	dir := l.shareDir
	l.mu.Unlock()
	http.ServeFile(w, r, filepath.Join(dir, name))
}

func (l *lanShareServer) handleUpload(w http.ResponseWriter, r *http.Request) {
	if !l.verifyPin(r) || r.Method != http.MethodPost {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	l.mu.Lock()
	dir, allowUp, pin := l.shareDir, l.allowUp, l.pinCode
	l.mu.Unlock()
	if !allowUp {
		http.Error(w, "Upload disabled", http.StatusForbidden)
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	defer file.Close()
	safeName := filepath.Base(hdr.Filename)
	out, err := os.Create(filepath.Join(dir, safeName))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_, _ = io.Copy(out, file)
	_ = out.Close()
	http.Redirect(w, r, "/?pin="+pin, http.StatusSeeOther)
}

func detectLANIPv4() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "127.0.0.1"
	}
	var fallback string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		lowerName := strings.ToLower(iface.Name)
		if strings.Contains(lowerName, "tun") || strings.Contains(lowerName, "mihomo") || strings.Contains(lowerName, "clash") || strings.Contains(lowerName, "vethernet") || strings.Contains(lowerName, "wsl") {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			v4 := ipNet.IP.To4()
			if v4 == nil || v4.IsLoopback() || v4.IsLinkLocalUnicast() {
				continue
			}
			// 跳过 Clash/TUN 虚拟网段 198.18.0.0/15
			if v4[0] == 198 && (v4[1] == 18 || v4[1] == 19) {
				continue
			}
			if v4[0] == 192 && v4[1] == 168 {
				return v4.String()
			}
			if fallback == "" && (v4[0] == 10 || (v4[0] == 172 && v4[1] >= 16 && v4[1] <= 31)) {
				fallback = v4.String()
			}
		}
	}
	if fallback != "" {
		return fallback
	}
	return "127.0.0.1"
}

func randomSixDigitPin() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	val := (uint32(b[0])<<16 | uint32(b[1])<<8 | uint32(b[2])) % 1000000
	return fmt.Sprintf("%06d", val)
}

func formatInt(v int) string { return strconv.Itoa(v) }
