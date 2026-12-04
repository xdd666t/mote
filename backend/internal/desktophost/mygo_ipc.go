package desktophost

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"sync"

	"github.com/egoist/mygo"

	"mote/backend/internal/app/desktopipc"
)

type BroadcastPayload struct {
	Topic     string         `json:"topic"`
	Payload   jsontext.Value `json:"payload"`
	Timestamp int64          `json:"timestamp"`
}

type MoteIPCService struct {
	mu     sync.RWMutex
	server *desktopipc.Server
}

func (s *MoteIPCService) setServer(srv *desktopipc.Server) {
	s.mu.Lock()
	s.server = srv
	s.mu.Unlock()
}

// Invoke 接收前端 window.mygo.call("Mote.Invoke", method, params) 并派发至本地 RPC 调度器。
func (s *MoteIPCService) Invoke(ctx context.Context, method string, params jsontext.Value) (jsontext.Value, error) {
	s.mu.RLock()
	srv := s.server
	s.mu.RUnlock()
	if srv == nil {
		return nil, fmt.Errorf("本地 IPC 服务尚未就绪")
	}
	trimmed := strings.TrimSpace(method)
	if trimmed == "" {
		return nil, fmt.Errorf("IPC 方法名不能为空")
	}
	var rawParams json.RawMessage
	if len(params) > 0 {
		rawParams = json.RawMessage(params)
	}
	res, err := srv.Dispatch(ctx, trimmed, rawParams)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(res)
	if err != nil {
		return nil, fmt.Errorf("序列化 IPC 结果失败 (%s): %w", trimmed, err)
	}
	return jsontext.Value(encoded), nil
}

var (
	bindOnce   sync.Once
	ipcService = &MoteIPCService{}
	ipcEvent   *mygo.Event[BroadcastPayload]
)

func HasEmbeddedIndex(staticFS fs.FS) bool {
	if staticFS == nil {
		return false
	}
	info, err := fs.Stat(staticFS, "index.html")
	return err == nil && !info.IsDir()
}

func BindMyGoIPC(server *desktopipc.Server, staticFS fs.FS) (embeddedReady bool, unsubscribe func()) {
	bindOnce.Do(func() {
		mygo.BindAs("Mote", ipcService)
		ipcEvent = mygo.NewEvent[BroadcastPayload]("mote:event")
	})
	ipcService.setServer(server)

	if HasEmbeddedIndex(staticFS) {
		mygo.SetFrontend(staticFS)
		embeddedReady = true
	} else if mygo.IsDev() && strings.TrimSpace(os.Getenv("MYGO_DEV_URL")) != "" {
		embeddedReady = true
	}

	if server == nil {
		return embeddedReady, func() {}
	}
	evCh, unsub := server.Subscribe()
	go func() {
		for ev := range evCh {
			raw, err := json.Marshal(ev.Payload)
			if err != nil {
				raw = []byte("null")
			}
			if ipcEvent != nil {
				_ = ipcEvent.Broadcast(BroadcastPayload{
					Topic:     ev.Topic,
					Payload:   jsontext.Value(raw),
					Timestamp: ev.Timestamp,
				})
			}
		}
	}()
	return embeddedReady, unsub
}
