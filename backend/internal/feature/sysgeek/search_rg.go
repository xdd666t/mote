package sysgeek

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"mote/backend/internal/core/process"
)

type RipgrepSearchRequest struct {
	RootDir       string `json:"rootDir"`
	Pattern       string `json:"pattern"`
	IsRegex       bool   `json:"isRegex"`
	CaseSensitive bool   `json:"caseSensitive"`
	GlobFilter    string `json:"globFilter,omitempty"`
	MaxResults    int    `json:"maxResults,omitempty"`
}

type RipgrepMatch struct {
	FilePath   string `json:"filePath"`
	LineNumber int    `json:"lineNumber"`
	Column     int    `json:"column"`
	LineText   string `json:"lineText"`
	MatchText  string `json:"matchText"`
}

type RipgrepSearchResult struct {
	RootDir    string         `json:"rootDir"`
	EngineUsed string         `json:"engineUsed"`
	Matches    []RipgrepMatch `json:"matches"`
	Truncated  bool           `json:"truncated"`
	ElapsedMs  int64          `json:"elapsedMs"`
}

// RipgrepSearch 优先调用原生 ripgrep (rg --json) 极速检索代码与文档；未安装时自动回退纯 Go 流式搜索。
func (r *Runtime) RipgrepSearch(ctx context.Context, req RipgrepSearchRequest) (RipgrepSearchResult, error) {
	t0 := time.Now()
	root := filepath.Clean(strings.TrimSpace(req.RootDir))
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return RipgrepSearchResult{}, fmt.Errorf("搜索目录不存在: %s", root)
	}
	pattern := strings.TrimSpace(req.Pattern)
	if pattern == "" {
		return RipgrepSearchResult{}, fmt.Errorf("请输入搜索关键词或正则表达式")
	}
	limit := req.MaxResults
	if limit <= 0 || limit > 1000 {
		limit = 300
	}

	if bin, ok := r.lookupBinary("ripgrep"); ok {
		args := []string{"--json", "--max-count", "50", "--max-filesize", "8M"}
		if !req.IsRegex {
			args = append(args, "--fixed-strings")
		}
		if !req.CaseSensitive {
			args = append(args, "--ignore-case")
		}
		if g := strings.TrimSpace(req.GlobFilter); g != "" {
			args = append(args, "--glob", g)
		}
		args = append(args, "--", pattern, root)

		c, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()

		matches := make([]RipgrepMatch, 0, 64)
		truncated := false
		_, _ = process.RunOneShot(c, process.StartOptions{
			Name:       "ripgrep",
			Executable: bin,
			Args:       args,
			OnLine: func(line string) {
				if len(matches) >= limit {
					truncated = true
					return
				}
				m, ok := parseRipgrepJSONLine(line)
				if ok {
					matches = append(matches, m)
				}
			},
		})
		return RipgrepSearchResult{
			RootDir:    root,
			EngineUsed: "ripgrep",
			Matches:    matches,
			Truncated:  truncated,
			ElapsedMs:  time.Since(t0).Milliseconds(),
		}, nil
	}

	return builtinGoSearch(ctx, root, req, limit, t0)
}

func parseRipgrepJSONLine(line string) (RipgrepMatch, bool) {
	if !strings.Contains(line, `"type":"match"`) {
		return RipgrepMatch{}, false
	}
	var env struct {
		Type string `json:"type"`
		Data struct {
			Path       struct{ Text string `json:"text"` } `json:"path"`
			Lines      struct{ Text string `json:"text"` } `json:"lines"`
			LineNumber int                                  `json:"line_number"`
			Submatches []struct {
				Match struct{ Text string `json:"text"` } `json:"match"`
				Start int                                  `json:"start"`
			} `json:"submatches"`
		} `json:"data"`
	}
	if json.Unmarshal([]byte(line), &env) != nil || env.Type != "match" {
		return RipgrepMatch{}, false
	}
	col := 1
	matchText := ""
	if len(env.Data.Submatches) > 0 {
		col = env.Data.Submatches[0].Start + 1
		matchText = env.Data.Submatches[0].Match.Text
	}
	text := strings.TrimRight(env.Data.Lines.Text, "\r\n")
	if len(text) > 260 {
		text = text[:260] + "…"
	}
	return RipgrepMatch{
		FilePath:   env.Data.Path.Text,
		LineNumber: env.Data.LineNumber,
		Column:     col,
		LineText:   text,
		MatchText:  matchText,
	}, true
}

func builtinGoSearch(ctx context.Context, root string, req RipgrepSearchRequest, limit int, t0 time.Time) (RipgrepSearchResult, error) {
	var re *regexp.Regexp
	if req.IsRegex {
		pat := req.Pattern
		if !req.CaseSensitive {
			pat = "(?i)" + pat
		}
		var err error
		re, err = regexp.Compile(pat)
		if err != nil {
			return RipgrepSearchResult{}, fmt.Errorf("正则表达式无效: %w", err)
		}
	}
	needle := req.Pattern
	if !req.CaseSensitive {
		needle = strings.ToLower(needle)
	}
	glob := strings.TrimSpace(req.GlobFilter)
	matches := make([]RipgrepMatch, 0, 64)
	truncated := false

	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, wErr error) error {
		if wErr != nil || ctx.Err() != nil {
			return nil
		}
		if d.IsDir() {
			n := d.Name()
			if n == ".git" || n == "node_modules" || n == "dist" || n == "build" || n == "$RECYCLE.BIN" {
				return filepath.SkipDir
			}
			return nil
		}
		if len(matches) >= limit {
			truncated = true
			return fs.SkipAll
		}
		if glob != "" {
			ok, _ := filepath.Match(glob, d.Name())
			if !ok {
				return nil
			}
		}
		fi, statErr := d.Info()
		if statErr != nil || fi.Size() > 4*1024*1024 || fi.Size() == 0 {
			return nil
		}
		f, openErr := os.Open(p)
		if openErr != nil {
			return nil
		}
		defer f.Close()

		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 32*1024), 512*1024)
		lineNo := 0
		for sc.Scan() {
			lineNo++
			line := sc.Text()
			if strings.ContainsRune(line, 0) {
				break // binary file
			}
			col := -1
			mText := ""
			if re != nil {
				if loc := re.FindStringIndex(line); loc != nil {
					col = loc[0] + 1
					mText = line[loc[0]:loc[1]]
				}
			} else {
				hay := line
				if !req.CaseSensitive {
					hay = strings.ToLower(line)
				}
				if idx := strings.Index(hay, needle); idx >= 0 {
					col = idx + 1
					mText = line[idx : idx+len(req.Pattern)]
				}
			}
			if col > 0 {
				display := line
				if len(display) > 260 {
					display = display[:260] + "…"
				}
				matches = append(matches, RipgrepMatch{
					FilePath:   p,
					LineNumber: lineNo,
					Column:     col,
					LineText:   display,
					MatchText:  mText,
				})
				if len(matches) >= limit {
					truncated = true
					return fs.SkipAll
				}
			}
		}
		return nil
	})

	return RipgrepSearchResult{
		RootDir:    root,
		EngineUsed: "builtin-go",
		Matches:    matches,
		Truncated:  truncated,
		ElapsedMs:  time.Since(t0).Milliseconds(),
	}, nil
}
