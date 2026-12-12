package process

import (
	"fmt"
	"golang.org/x/sys/windows"
)

func LaunchIdentity(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	var birth, exit, kernel, user windows.Filetime
	if windows.GetProcessTimes(h, &birth, &exit, &kernel, &user) != nil || exit != (windows.Filetime{}) {
		return ""
	}
	return fmt.Sprintf("%d:%d:%d", pid, birth.HighDateTime, birth.LowDateTime)
}
