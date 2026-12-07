package persistence

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestSQLiteReadWritePoolConcurrency(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "rw_test.db")
	st, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	defer func() { _ = st.Close() }()

	ctx := context.Background()
	if st.ReadDB() == nil {
		t.Fatalf("expected ReadDB to be initialized")
	}

	nowMs := time.Now().UnixMilli()
	for i := 0; i < 20; i++ {
		if err := st.PutDocument(ctx, "bench", fmt.Sprintf("k%02d", i), fmt.Sprintf(`{"v":%d}`, i), nowMs); err != nil {
			t.Fatalf("seed PutDocument: %v", err)
		}
	}

	var wg sync.WaitGroup
	errCh := make(chan error, 32)
	// 并发多读 + 写入验证 WAL 读写分离无锁死与数据竞态
	for r := 0; r < 6; r++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				payload, found, gErr := st.GetDocument(ctx, "bench", fmt.Sprintf("k%02d", i%20))
				if gErr != nil || !found || payload == "" {
					errCh <- fmt.Errorf("reader %d GetDocument failed: found=%v err=%v", id, found, gErr)
					return
				}
				if i%10 == 0 {
					docs, lErr := st.ListDocuments(ctx, "bench", "")
					if lErr != nil || len(docs) < 20 {
						errCh <- fmt.Errorf("reader %d ListDocuments failed: len=%d err=%v", id, len(docs), lErr)
						return
					}
				}
			}
		}(r)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 30; i++ {
			if wErr := st.PutDocument(ctx, "bench", fmt.Sprintf("w%02d", i), fmt.Sprintf(`{"w":%d}`, i), nowMs+int64(i)); wErr != nil {
				errCh <- fmt.Errorf("writer PutDocument failed: %v", wErr)
				return
			}
		}
	}()
	wg.Wait()
	close(errCh)
	for e := range errCh {
		t.Fatal(e)
	}
}
