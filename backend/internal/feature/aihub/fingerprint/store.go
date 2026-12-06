package fingerprint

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

	"mote/backend/internal/feature/aihub/model"
	"mote/backend/internal/feature/aihub/store"
)

// Service 管理设备指纹档案生成、宿主采集、账号绑定与隔离目录解析。
type Service struct {
	repo          *store.Repository
	HostDataRoots func(platformID string) []string
}

func NewService(repo *store.Repository, hostDataRoots func(platformID string) []string) *Service {
	return &Service{
		repo:          repo,
		HostDataRoots: hostDataRoots,
	}
}

func RandomHex64() string {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func FormatSqmUUID(uuidLower string) string {
	clean := strings.Trim(strings.TrimSpace(uuidLower), "{}")
	if clean == "" {
		clean = model.RandomUUIDv4()
	}
	return "{" + strings.ToUpper(clean) + "}"
}

func NewGeneratedProfile(name, platformHint string) model.DeviceFingerprintProfile {
	now := time.Now().UnixMilli()
	devID := model.RandomUUIDv4()
	sqmRaw := model.RandomUUIDv4()
	if strings.TrimSpace(name) == "" {
		name = "独立指纹 " + devID[:6]
	}
	return model.DeviceFingerprintProfile{
		ID:               "fp_" + model.RandomHex(5),
		Name:             strings.TrimSpace(name),
		Source:           "generated",
		PlatformHint:     strings.ToLower(strings.TrimSpace(platformHint)),
		MachineID:        RandomHex64(),
		MacMachineID:     RandomHex64(),
		DevDeviceID:      devID,
		SqmID:            FormatSqmUUID(sqmRaw),
		ServiceMachineID: devID,
		CLIMachineID:     model.RandomUUIDv4(),
		CreatedAt:        now,
		UpdatedAt:        now,
	}
}

func NormalizeProfile(fp model.DeviceFingerprintProfile) model.DeviceFingerprintProfile {
	if strings.TrimSpace(fp.MachineID) == "" {
		fp.MachineID = RandomHex64()
	}
	if strings.TrimSpace(fp.MacMachineID) == "" {
		fp.MacMachineID = RandomHex64()
	}
	if strings.TrimSpace(fp.DevDeviceID) == "" {
		fp.DevDeviceID = model.RandomUUIDv4()
	}
	if strings.TrimSpace(fp.SqmID) == "" {
		fp.SqmID = FormatSqmUUID(model.RandomUUIDv4())
	} else if !strings.HasPrefix(fp.SqmID, "{") {
		fp.SqmID = FormatSqmUUID(fp.SqmID)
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

func NormalizeMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case model.FingerprintModeBoundProfile:
		return model.FingerprintModeBoundProfile
	case model.FingerprintModeSystemDefault:
		return model.FingerprintModeSystemDefault
	default:
		return model.FingerprintModeAutoIsolated
	}
}

func ShortLabel(fp *model.DeviceFingerprintProfile) string {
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

func (s *Service) ListProfiles() []model.DeviceFingerprintProfile {
	var out []model.DeviceFingerprintProfile
	s.repo.Read(func(st *model.PersistedHubStateV4) {
		out = make([]model.DeviceFingerprintProfile, len(st.FingerprintProfiles))
		copy(out, st.FingerprintProfiles)
	})
	return out
}

func (s *Service) GenerateProfile(ctx context.Context, name, platformHint string) (model.DeviceFingerprintProfile, error) {
	fp := NewGeneratedProfile(name, platformHint)
	err := s.repo.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		st.FingerprintProfiles = append(st.FingerprintProfiles, fp)
		return true, nil
	})
	return fp, err
}

func (s *Service) UpsertProfile(ctx context.Context, in model.FingerprintProfileInput) (model.DeviceFingerprintProfile, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return model.DeviceFingerprintProfile{}, errors.New("设备指纹名称不能为空")
	}
	now := time.Now().UnixMilli()
	var saved model.DeviceFingerprintProfile
	err := s.repo.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		if strings.TrimSpace(in.ID) != "" {
			for i := range st.FingerprintProfiles {
				if st.FingerprintProfiles[i].ID == strings.TrimSpace(in.ID) {
					cur := st.FingerprintProfiles[i]
					cur.Name = name
					if strings.TrimSpace(in.PlatformHint) != "" {
						cur.PlatformHint = strings.ToLower(strings.TrimSpace(in.PlatformHint))
					}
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
						cur.SqmID = FormatSqmUUID(in.SqmID)
					}
					if strings.TrimSpace(in.ServiceMachineID) != "" {
						cur.ServiceMachineID = strings.TrimSpace(in.ServiceMachineID)
					}
					if strings.TrimSpace(in.CLIMachineID) != "" {
						cur.CLIMachineID = strings.TrimSpace(in.CLIMachineID)
					}
					cur.Notes = strings.TrimSpace(in.Notes)
					cur.UpdatedAt = now
					cur = NormalizeProfile(cur)
					st.FingerprintProfiles[i] = cur
					saved = cur
					return true, nil
				}
			}
		}
		saved = NormalizeProfile(model.DeviceFingerprintProfile{
			ID:               "fp_" + model.RandomHex(5),
			Name:             name,
			Source:           "manual",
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
		st.FingerprintProfiles = append(st.FingerprintProfiles, saved)
		return true, nil
	})
	return saved, err
}

func (s *Service) CaptureHostFingerprint(ctx context.Context, platformID, name string) (model.DeviceFingerprintProfile, error) {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	fp, ok := s.ReadHostPlatformFingerprint(plat)
	if !ok {
		return model.DeviceFingerprintProfile{}, fmt.Errorf("未在本机 %s 数据目录中发现可采集的设备指纹文件", plat)
	}
	now := time.Now().UnixMilli()
	fp.ID = "fp_" + model.RandomHex(5)
	if strings.TrimSpace(name) != "" {
		fp.Name = strings.TrimSpace(name)
	} else {
		fp.Name = fmt.Sprintf("宿主 %s 指纹 (%s)", strings.ToUpper(plat), ShortLabel(&fp))
	}
	fp.Source = "captured_host"
	fp.PlatformHint = plat
	fp.CreatedAt = now
	fp.UpdatedAt = now
	fp = NormalizeProfile(fp)
	err := s.repo.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		st.FingerprintProfiles = append(st.FingerprintProfiles, fp)
		return true, nil
	})
	return fp, err
}

func (s *Service) DeleteProfile(ctx context.Context, fpID string) error {
	id := strings.TrimSpace(fpID)
	if id == "" {
		return errors.New("缺少设备指纹 ID")
	}
	return s.repo.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		idx := -1
		for i := range st.FingerprintProfiles {
			if st.FingerprintProfiles[i].ID == id {
				idx = i
				break
			}
		}
		if idx < 0 {
			return false, fmt.Errorf("未找到设备指纹档案: %s", id)
		}
		st.FingerprintProfiles = append(st.FingerprintProfiles[:idx], st.FingerprintProfiles[idx+1:]...)
		for k, v := range st.AccountFingerprintBindings {
			if v == id {
				delete(st.AccountFingerprintBindings, k)
			}
		}
		for i := range st.Instances {
			if st.Instances[i].FingerprintID == id {
				st.Instances[i].FingerprintID = ""
				st.Instances[i].FingerprintMode = model.FingerprintModeAutoIsolated
			}
		}
		return true, nil
	})
}

func (s *Service) SetAccountBinding(ctx context.Context, platformID, accountID, fpID string) error {
	plat := strings.ToLower(strings.TrimSpace(platformID))
	accID := strings.TrimSpace(accountID)
	if plat == "" || accID == "" {
		return errors.New("缺少平台或账号 ID")
	}
	key := plat + ":" + accID
	fpID = strings.TrimSpace(fpID)
	return s.repo.Mutate(ctx, func(st *model.PersistedHubStateV4) (bool, error) {
		if st.AccountFingerprintBindings == nil {
			st.AccountFingerprintBindings = make(map[string]string)
		}
		if fpID == "" {
			delete(st.AccountFingerprintBindings, key)
		} else {
			found := false
			for _, p := range st.FingerprintProfiles {
				if p.ID == fpID {
					found = true
					break
				}
			}
			if !found {
				return false, fmt.Errorf("设备指纹档案不存在: %s", fpID)
			}
			st.AccountFingerprintBindings[key] = fpID
		}
		return true, nil
	})
}

func (s *Service) ResolveEffectiveLocked(st *model.PersistedHubStateV4, inst model.ManagedInstance) (*model.DeviceFingerprintProfile, string) {
	find := func(id string) (model.DeviceFingerprintProfile, bool) {
		for _, fp := range st.FingerprintProfiles {
			if fp.ID == id {
				return fp, true
			}
		}
		return model.DeviceFingerprintProfile{}, false
	}
	mode := NormalizeMode(inst.FingerprintMode)
	if mode == model.FingerprintModeSystemDefault {
		return nil, "跟随宿主默认"
	}
	if mode == model.FingerprintModeBoundProfile && strings.TrimSpace(inst.FingerprintID) != "" {
		if fp, ok := find(strings.TrimSpace(inst.FingerprintID)); ok {
			cp := NormalizeProfile(fp)
			return &cp, cp.Name
		}
	}
	if strings.TrimSpace(inst.BindAccountID) != "" {
		key := strings.ToLower(strings.TrimSpace(inst.Platform)) + ":" + strings.TrimSpace(inst.BindAccountID)
		if boundID := strings.TrimSpace(st.AccountFingerprintBindings[key]); boundID != "" {
			if fp, ok := find(boundID); ok {
				cp := NormalizeProfile(fp)
				return &cp, cp.Name + "（账号绑定）"
			}
		}
	}
	if inst.InlineFingerprint != nil {
		cp := NormalizeProfile(*inst.InlineFingerprint)
		return &cp, "实例自动独立指纹"
	}
	return nil, "待生成独立指纹"
}

func (s *Service) ReadHostPlatformFingerprint(platformID string) (model.DeviceFingerprintProfile, bool) {
	if s.HostDataRoots == nil {
		return model.DeviceFingerprintProfile{}, false
	}
	for _, root := range s.HostDataRoots(platformID) {
		if fp, ok := ReadFingerprintFromUserDataDir(root); ok {
			return fp, true
		}
	}
	return model.DeviceFingerprintProfile{}, false
}

func firstNonEmptyMapString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func ReadFingerprintFromUserDataDir(dataRoot string) (model.DeviceFingerprintProfile, bool) {
	var fp model.DeviceFingerprintProfile
	found := false
	storagePath := filepath.Join(dataRoot, "User", "globalStorage", "storage.json")
	if raw, err := os.ReadFile(storagePath); err == nil {
		var doc map[string]any
		if json.Unmarshal(raw, &doc) == nil && doc != nil {
			fp.MachineID = firstNonEmptyMapString(doc, "telemetry.machineId")
			fp.MacMachineID = firstNonEmptyMapString(doc, "telemetry.macMachineId")
			fp.DevDeviceID = firstNonEmptyMapString(doc, "telemetry.devDeviceId")
			fp.SqmID = firstNonEmptyMapString(doc, "telemetry.sqmId")
			fp.ServiceMachineID = firstNonEmptyMapString(doc, "storage.serviceMachineId")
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

