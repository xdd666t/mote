package process

import (
	"runtime"
	"strings"
)

// ManagedTerminalCommand 在宿主 shell 中保留可重识别的标识，参数逐个引用。
func ManagedTerminalCommand(marker, exe string, args []string) string {
	win := runtime.GOOS == "windows"
	quote := func(v string) string {
		escape := "'\\''"
		if win {
			escape = "''"
		}
		return "'" + strings.ReplaceAll(v, "'", escape) + "'"
	}
	words := []string{quote(exe)}
	for _, arg := range args {
		words = append(words, quote(arg))
	}
	cmd := strings.Join(words, " ")
	if win {
		return "$env:MOTE_INSTANCE=" + quote(marker) + "; & " + cmd + "; exit $LASTEXITCODE"
	}
	return "MOTE_INSTANCE=" + quote(marker) + "; " + cmd + "; exit $?"
}
