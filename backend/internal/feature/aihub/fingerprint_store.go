package aihub

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func randomHex64() string {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func formatSqmUUID(uuidLower string) string {
	clean := strings.Trim(strings.TrimSpace(uuidLower), "{}")
	if clean == "" {
		clean = randomUUIDv4()
	}
	return "{" + strings.ToUpper(clean) + "}"
}

func newGeneratedFingerprintProfile(name, platformHint string) DeviceFingerprintProfile {
	now := time.Now().UnixMilli()
	devID := randomUUIDv4()
	sqmRaw := randomUUIDv4()
	if strings.TrimSpace(name) == "" {
		name = "独立指纹 " + devID[:6]
	}
	return DeviceFingerprintProfile{
		ID:               "fp_" + randomHex(5),
		Name:             strings.TrimSpace(name),
		Source:           "generated",
		PlatformHint:     strings.ToLower(strings.TrimSpace(platformHint)),
		MachineID:        randomHex64(),
		MacMachineID:     randomHex64(),
		DevDeviceID:      devID,
		SqmID:            formatSqmUUID(sqmRaw),
		ServiceMachineID: devID,
		CLIMachineID:     randomUUIDv4(),
		CreatedAt:        now,
		UpdatedAt:        now,
	}
}

func normalizeFingerprintProfile(fp DeviceFingerprintProfile) DeviceFingerprintProfile {
	if strings.TrimSpace(fp.MachineID) == "" {
		fp.MachineID = randomHex64()
	}
	if strings.TrimSpace(fp.MacMachineID) == "" {
		fp.MacMachineID = randomHex64()
	}
	if strings.TrimSpace(fp.DevDeviceID) == "" {
		fp.DevDeviceID = randomUUIDv4()
	}
	if strings.TrimSpace(fp.SqmID) == "" {
		fp.SqmID = formatSqmUUID(randomUUIDv4())
	} else if !strings.HasPrefix(fp.SqmID, "{") {
		fp.SqmID = formatSqmUUID(fp.SqmID)
	}
	if strings.TrimSpace(fp.ServiceMachineID) == "" {
		fp.ServiceMachineID = fp.DevDeviceID
	}
	if strings.TrimSpace(fp.CLIMachineID) == "" {
		fp.CLIMachineID = fp.DevDeviceID
	}
	if strings.TrimSpace(fp.Source) == "" {
		fp.Source = "generated"
	}
	return fp
}

func normalizeFingerprintMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case FingerprintModeBoundProfile:
		return FingerprintModeBoundProfile
	case FingerprintModeSystemDefault:
		return FingerprintModeSystemDefault
	default:
		return FingerprintModeAutoIsolated
	}
}

func fingerprintShortLabel(fp *DeviceFingerprintProfile) string {
	if fp == nil {
		return ""
	}
	if len(fp.DevDeviceID) >= 8 {
		return fp.DevDeviceID[:8]
	}
	if len(fp.MachineID) >= 8 {
		return fp.MachineID[:8]
	}
	return fp.ID
}

// ListFingerprintProfiles 返回持久化设备指纹库列表。
func (r *Runtime) ListFingerprintProfiles() []DeviceFingerprintProfile {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]DeviceFingerprintProfile, len(r.state.FingerprintProfiles))
	copy(out, r.state.FingerprintProfiles)
	return out
}

// GenerateFingerprintProfile 快速生成一份全新合规设备指纹档案并落库。
func (r *Runtime) GenerateFingerprintProfile(ctx context.Context, name, platformHint string) (HubSnapshot, DeviceFingerprintProfile, error) {
	fp := newGeneratedFingerprintProfile(name, platformHint)
	r.mu.Lock()
	r.state.FingerprintProfiles = append(r.state.FingerprintProfiles, fp)
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), DeviceFingerprintProfile{}, err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, fp, nil
}

// UpsertFingerprintProfile 新建或更新设备指纹库中的档案。
func (r *Runtime) UpsertFingerprintProfile(ctx context.Context, in FingerprintProfileInput) (HubSnapshot, DeviceFingerprintProfile, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return r.Snapshot(), DeviceFingerprintProfile{}, errors.New("指纹档案名称不能为空")
	}
	now := time.Now().UnixMilli()
	var saved DeviceFingerprintProfile
	r.mu.Lock()
	if strings.TrimSpace(in.ID) != "" {
		idx := -1
		for i := range r.state.FingerprintProfiles {
			if r.state.FingerprintProfiles[i].ID == in.ID {
				idx = i
				break
			}
		}
		if idx < 0 {
			r.mu.Unlock()
			return r.Snapshot(), DeviceFingerprintProfile{}, fmt.Errorf("未找到指纹档案: %s", in.ID)
		}
		cur := &r.state.FingerprintProfiles[idx]
		cur.Name = name
		cur.PlatformHint = strings.ToLower(strings.TrimSpace(in.PlatformHint))
		if strings.TrimSpace(in.MachineID) != "" {
			cur.MachineID = strings.TrimSpace(in.MachineID)
		}
		if strings.TrimSpace(in.MacMachineID) != "" {
			cur.MacMachineID = strings.TrimSpace(in.MacMachineID)
		}
		if strings.TrimSpace(in.DevDeviceID) != "" {
			cur.DevDeviceID = strings.TrimSpace(in.DevDeviceID)
		}
		if strings.TrimSpace(in.SqmID) != "" {
			cur.SqmID = formatSqmUUID(in.SqmID)
		}
		if strings.TrimSpace(in.ServiceMachineID) != "" {
			cur.ServiceMachineID = strings.TrimSpace(in.ServiceMachineID)
		}
		if strings.TrimSpace(in.CLIMachineID) != "" {
			cur.CLIMachineID = strings.TrimSpace(in.CLIMachineID)
		}
		cur.Notes = strings.TrimSpace(in.Notes)
		cur.UpdatedAt = now
		*cur = normalizeFingerprintProfile(*cur)
		saved = *cur
	} else {
		fp := normalizeFingerprintProfile(DeviceFingerprintProfile{
			ID:               "fp_" + randomHex(5),
			Name:             name,
			Source:           "generated",
			PlatformHint:     strings.ToLower(strings.TrimSpace(in.PlatformHint)),
			MachineID:        strings.TrimSpace(in.MachineID),
			MacMachineID:     strings.TrimSpace(in.MacMachineID),
			DevDeviceID:      strings.TrimSpace(in.DevDeviceID),
			SqmID:            strings.TrimSpace(in.SqmID),
			ServiceMachineID: strings.TrimSpace(in.ServiceMachineID),
			CLIMachineID:     strings.TrimSpace(in.CLIMachineID),
			Notes:            strings.TrimSpace(in.Notes),
			CreatedAt:        now,
			UpdatedAt:        now,
		})
		r.state.FingerprintProfiles = append(r.state.FingerprintProfiles, fp)
		saved = fp
	}
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), DeviceFingerprintProfile{}, err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, saved, nil
}

// CaptureHostFingerprint 只读采集宿主机指定平台主客户端当前的设备标识，存为独立可复用指纹档案（适合主力号零变动迁入隔离实例）。
func (r *Runtime) CaptureHostFingerprint(ctx context.Context, platformID, name string) (HubSnapshot, DeviceFingerprintProfile, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	if !isValidPlatform(plat) {
		return r.Snapshot(), DeviceFingerprintProfile{}, fmt.Errorf("不支持的平台: %s", platformID)
	}
	captured, ok := r.readHostPlatformFingerprint(plat)
	if !ok {
		return r.Snapshot(), DeviceFingerprintProfile{}, fmt.Errorf("未在本机 %s 默认数据目录中读取到可采集的 storage.json / machineid", plat)
	}
	now := time.Now().UnixMilli()
	if strings.TrimSpace(name) == "" {
		name = fmt.Sprintf("本机采集 (%s)", strings.ToUpper(plat))
	}
	captured.ID = "fp_" + randomHex(5)
	captured.Name = strings.TrimSpace(name)
	captured.Source = "captured_host"
	captured.PlatformHint = plat
	captured.CreatedAt = now
	captured.UpdatedAt = now
	captured = normalizeFingerprintProfile(captured)

	r.mu.Lock()
	r.state.FingerprintProfiles = append(r.state.FingerprintProfiles, captured)
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), DeviceFingerprintProfile{}, err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, captured, nil
}

// DeleteFingerprintProfile 删除设备指纹档案，并解除已绑定的账号/实例引用（实例回退到自动独立指纹）。
func (r *Runtime) DeleteFingerprintProfile(ctx context.Context, fpID string) (HubSnapshot, error) {
	id := strings.TrimSpace(fpID)
	if id == "" {
		return r.Snapshot(), errors.New("指纹档案 ID 不能为空")
	}
	r.mu.Lock()
	idx := -1
	for i := range r.state.FingerprintProfiles {
		if r.state.FingerprintProfiles[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		r.mu.Unlock()
		return r.Snapshot(), fmt.Errorf("未找到指纹档案: %s", id)
	}
	r.state.FingerprintProfiles = append(r.state.FingerprintProfiles[:idx], r.state.FingerprintProfiles[idx+1:]...)
	for k, v := range r.state.AccountFingerprintBindings {
		if v == id {
			delete(r.state.AccountFingerprintBindings, k)
		}
	}
	for i := range r.state.Instances {
		if r.state.Instances[i].FingerprintID == id {
			r.state.Instances[i].FingerprintID = ""
			if r.state.Instances[i].FingerprintMode == FingerprintModeBoundProfile {
				r.state.Instances[i].FingerprintMode = FingerprintModeAutoIsolated
			}
		}
	}
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

// SetAccountFingerprintBinding 为指定账号绑定或解绑默认持久化设备指纹档案。
func (r *Runtime) SetAccountFingerprintBinding(ctx context.Context, platformID, accountID, fpID string) (HubSnapshot, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	accID := strings.TrimSpace(accountID)
	if !isValidPlatform(plat) || accID == "" {
		return r.Snapshot(), errors.New("平台或账号 ID 不能为空")
	}
	fid := strings.TrimSpace(fpID)
	key := plat + ":" + accID
	r.mu.Lock()
	if fid == "" {
		delete(r.state.AccountFingerprintBindings, key)
	} else {
		if _, ok := r.findFingerprintProfileLocked(fid); !ok {
			r.mu.Unlock()
			return r.Snapshot(), fmt.Errorf("未找到指纹档案: %s", fid)
		}
		if r.state.AccountFingerprintBindings == nil {
			r.state.AccountFingerprintBindings = make(map[string]string)
		}
		r.state.AccountFingerprintBindings[key] = fid
	}
	err := r.saveStateLocked(ctx)
	r.mu.Unlock()
	if err != nil {
		return r.Snapshot(), err
	}
	snap := r.Snapshot()
	r.broadcastSnapshotWith(snap)
	return snap, nil
}

func (r *Runtime) findFingerprintProfileLocked(id string) (DeviceFingerprintProfile, bool) {
	for _, fp := range r.state.FingerprintProfiles {
		if fp.ID == id {
			return fp, true
		}
	}
	return DeviceFingerprintProfile{}, false
}

// resolveEffectiveFingerprintLocked 解析实例生效的粘性指纹档案（nil 代表 system_default 不干预）。
func (r *Runtime) resolveEffectiveFingerprintLocked(inst ManagedInstance) (*DeviceFingerprintProfile, string) {
	mode := normalizeFingerprintMode(inst.FingerprintMode)
	if mode == FingerprintModeSystemDefault {
		return nil, "系统默认"
	}
	if mode == FingerprintModeBoundProfile && strings.TrimSpace(inst.FingerprintID) != "" {
		if fp, ok := r.findFingerprintProfileLocked(strings.TrimSpace(inst.FingerprintID)); ok {
			cp := fp
			return &cp, fp.Name
		}
	}
	// 若绑定账号已指定默认设备指纹，在 auto_isolated 下优先继承账号粘性指纹以防重开实例换设备
	if accID := strings.TrimSpace(inst.BindAccountID); accID != "" {
		if accFPID, ok := r.state.AccountFingerprintBindings[inst.Platform+":"+accID]; ok && accFPID != "" {
			if fp, found := r.findFingerprintProfileLocked(accFPID); found {
				cp := fp
				return &cp, fp.Name
			}
		}
	}
	if inst.InlineFingerprint != nil {
		cp := normalizeFingerprintProfile(*inst.InlineFingerprint)
		return &cp, "固定独立 · " + fingerprintShortLabel(&cp)
	}
	return nil, "待生成独立指纹"
}

func (r *Runtime) hostPlatformDataRoots(platformID string) []string {
	switch platformID {
	case PlatformAntigravity:
		return []string{
			filepath.Join(r.appDataDir, "Antigravity"),
			filepath.Join(r.appDataDir, "Antigravity IDE"),
		}
	case PlatformCursor:
		return []string{r.cursorDataRoot()}
	case PlatformKiro:
		return []string{r.kiroDataRoot()}
	case PlatformWorkBuddy:
		return []string{filepath.Join(r.appDataDir, "WorkBuddy")}
	case PlatformTrae:
		roots := make([]string, 0, len(allTraeVariants))
		for _, v := range allTraeVariants {
			sp := r.traeStoragePathForVariant(v)
			roots = append(roots, filepath.Dir(filepath.Dir(filepath.Dir(sp))))
		}
		return roots
	case PlatformQoder:
		return []string{r.qoderIDEDataRoot(), r.qoderDesktopDir(QoderChannelCN), r.qoderDesktopDir(QoderChannelGlobal)}
	case PlatformCodex:
		return []string{filepath.Join(r.appDataDir, "Codex"), r.codexHomeDir()}
	default:
		return nil
	}
}

func (r *Runtime) readHostPlatformFingerprint(platformID string) (DeviceFingerprintProfile, bool) {
	for _, root := range r.hostPlatformDataRoots(platformID) {
		if strings.TrimSpace(root) == "" {
			continue
		}
		if fp, ok := readFingerprintFromUserDataDir(root); ok {
			if platformID == PlatformQoder {
				for _, ch := range allQoderChannels {
					if raw, err := os.ReadFile(filepath.Join(r.qoderCLIDir(ch), qoderCLIMachineFile)); err == nil {
						if mid := strings.TrimSpace(string(raw)); len(mid) >= 16 {
							fp.CLIMachineID = mid
							break
						}
					}
				}
			}
			return fp, true
		}
	}
	return DeviceFingerprintProfile{}, false
}

func readFingerprintFromUserDataDir(dataRoot string) (DeviceFingerprintProfile, bool) {
	var fp DeviceFingerprintProfile
	found := false
	storagePath := filepath.Join(dataRoot, "User", "globalStorage", "storage.json")
	if raw, err := os.ReadFile(storagePath); err == nil {
		var doc map[string]any
		if json.Unmarshal(raw, &doc) == nil && doc != nil {
			fp.MachineID = firstString(doc, "telemetry.machineId")
			fp.MacMachineID = firstString(doc, "telemetry.macMachineId")
			fp.DevDeviceID = firstString(doc, "telemetry.devDeviceId")
			fp.SqmID = firstString(doc, "telemetry.sqmId")
			fp.ServiceMachineID = firstString(doc, "storage.serviceMachineId")
			if fp.MachineID != "" || fp.DevDeviceID != "" || fp.SqmID != "" {
				found = true
			}
		}
	}
	if rawMid, err := os.ReadFile(filepath.Join(dataRoot, "machineid")); err == nil {
		if mid := strings.TrimSpace(string(rawMid)); mid != "" {
			if fp.DevDeviceID == "" {
				fp.DevDeviceID = mid
			}
			fp.CLIMachineID = mid
			found = true
		}
	}
	return fp, found
}
