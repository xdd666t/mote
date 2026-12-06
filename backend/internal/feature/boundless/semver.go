package boundless

import (
	"strconv"
	"strings"
)

// normalizeSemver 清洗版本号前缀与构建元数据后缀。
func normalizeSemver(raw string) string {
	cleaned := strings.TrimSpace(raw)
	cleaned = strings.TrimPrefix(cleaned, "v")
	cleaned = strings.TrimPrefix(cleaned, "V")
	if idx := strings.IndexByte(cleaned, '+'); idx >= 0 {
		cleaned = cleaned[:idx]
	}
	return strings.TrimSpace(cleaned)
}

// compareSemver 比较两个语义化版本号：-1 表示 a < b，0 表示相等，1 表示 a > b。
func compareSemver(a, b string) int {
	na, nb := normalizeSemver(a), normalizeSemver(b)
	if na == nb {
		return 0
	}
	if na == "" {
		return -1
	}
	if nb == "" {
		return 1
	}
	ar, apre, _ := strings.Cut(na, "-")
	br, bpre, _ := strings.Cut(nb, "-")
	if c := compareDotSegments(ar, br); c != 0 {
		return c
	}
	switch {
	case apre == bpre:
		return 0
	case apre == "":
		return 1
	case bpre == "":
		return -1
	default:
		return compareDotSegments(apre, bpre)
	}
}

func compareDotSegments(a, b string) int {
	af := strings.Split(a, ".")
	bf := strings.Split(b, ".")
	for i := 0; i < len(af) || i < len(bf); i++ {
		var x, y string
		if i < len(af) {
			x = af[i]
		}
		if i < len(bf) {
			y = bf[i]
		}
		if x == y {
			continue
		}
		if x == "" {
			return -1
		}
		if y == "" {
			return 1
		}
		xn, xerr := strconv.Atoi(x)
		yn, yerr := strconv.Atoi(y)
		switch {
		case xerr == nil && yerr == nil:
			if xn < yn {
				return -1
			}
			if xn > yn {
				return 1
			}
		case xerr == nil:
			return -1
		case yerr == nil:
			return 1
		default:
			return strings.Compare(x, y)
		}
	}
	return 0
}
