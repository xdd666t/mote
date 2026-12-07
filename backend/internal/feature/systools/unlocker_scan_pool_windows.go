//go:build windows

package systools

import (
	"context"
	"os"
	"runtime"
	"sync"

	"golang.org/x/sys/windows"
)

type ntPIDJob struct {
	pid     int
	handles []systemHandleTableEntryEx
}

type ntWorkerOutput struct {
	hits          map[int][]LockedHandleInfo
	protectedPIDs []int
}

func scanNTHandlesParallel(
	ctx context.Context,
	byPID map[int][]systemHandleTableEntryEx,
	target string,
	isDir bool,
	elevated bool,
	procMap map[int]*LockingProcessInfo,
) {
	if len(byPID) == 0 {
		return
	}
	workers := runtime.NumCPU()
	if workers < 2 {
		workers = 2
	}
	if workers > 8 {
		workers = 8
	}
	if len(byPID) < workers {
		workers = len(byPID)
	}

	jobs := make(chan ntPIDJob, len(byPID))
	for pid, handles := range byPID {
		jobs <- ntPIDJob{pid: pid, handles: handles}
	}
	close(jobs)

	outputs := make([]ntWorkerOutput, workers)
	curProc := windows.CurrentProcess()
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func(idx int) {
			defer wg.Done()
			localHits := make(map[int][]LockedHandleInfo)
			var localProtected []int
			for job := range jobs {
				if ctx.Err() != nil {
					return
				}
				hProc, openErr := windows.OpenProcess(windows.PROCESS_DUP_HANDLE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(job.pid))
				if openErr != nil {
					if !elevated {
						localProtected = append(localProtected, job.pid)
					}
					continue
				}
				for _, h := range job.handles {
					var dup windows.Handle
					if windows.DuplicateHandle(hProc, windows.Handle(h.HandleValue), curProc, &dup, 0, false, windows.DUPLICATE_SAME_ACCESS) != nil {
						continue
					}
					ft, _, _ := procGetFileType.Call(uintptr(dup))
					if ft != fileTypeDisk {
						_ = windows.CloseHandle(dup)
						continue
					}
					resolved := getFinalPathByHandle(dup)
					_ = windows.CloseHandle(dup)
					if resolved == "" {
						continue
					}
					if matchesLockTarget(resolved, target, isDir) {
						localHits[job.pid] = append(localHits[job.pid], LockedHandleInfo{
							HandleValue:      uint64(h.HandleValue),
							ObjectPath:       resolved,
							AccessMask:       h.GrantedAccess,
							CanCloseDirectly: true,
						})
					}
				}
				_ = windows.CloseHandle(hProc)
			}
			outputs[idx] = ntWorkerOutput{hits: localHits, protectedPIDs: localProtected}
		}(w)
	}
	wg.Wait()

	for _, out := range outputs {
		for _, pid := range out.protectedPIDs {
			if existing, ok := procMap[pid]; ok {
				existing.RequiresAdmin = true
				existing.CanUnlockWithoutAdmin = false
			}
		}
		for pid, handles := range out.hits {
			entry := getOrCreateLockProc(procMap, pid)
			if entry.Source == "rm" {
				entry.Source = "nt+rm"
			} else if entry.Source == "" {
				entry.Source = "nt"
			}
			entry.Handles = append(entry.Handles, handles...)
		}
	}
}

func runDualEngineScan(ctx context.Context, absPath, canonicalTarget string, isDir, elevated bool) map[int]*LockingProcessInfo {
	var rmHits []LockingProcessInfo
	ntMap := make(map[int]*LockingProcessInfo)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		rmHits = scanWithRestartManager(absPath, isDir)
	}()
	go func() {
		defer wg.Done()
		scanWithNTHandles(ctx, canonicalTarget, isDir, elevated, ntMap)
	}()
	wg.Wait()

	procMap := make(map[int]*LockingProcessInfo, len(rmHits)+len(ntMap))
	selfPID := os.Getpid()
	for _, h := range rmHits {
		if h.PID <= 0 || h.PID == selfPID {
			continue
		}
		entry := getOrCreateLockProc(procMap, h.PID)
		if entry.DisplayName == "" {
			entry.DisplayName = h.DisplayName
		}
		if entry.Name == "" {
			entry.Name = h.Name
		}
		if entry.AppType == "" || entry.AppType == "application" {
			entry.AppType = h.AppType
		}
		entry.Source = "rm"
	}
	for pid, ntEntry := range ntMap {
		entry := getOrCreateLockProc(procMap, pid)
		if entry.Source == "rm" {
			entry.Source = "nt+rm"
		} else {
			entry.Source = ntEntry.Source
		}
		entry.Handles = append(entry.Handles, ntEntry.Handles...)
		if ntEntry.RequiresAdmin {
			entry.RequiresAdmin = true
			entry.CanUnlockWithoutAdmin = false
		}
	}
	return procMap
}
