package server

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vanadiry/serein/core/checker"
	"github.com/vanadiry/serein/core/progress"
)

// onStart 必须在拿到并发槽位后才触发，并发数不能超过上限
func TestRunConcurrentHookedStartsAfterSemaphore(t *testing.T) {
	var mu sync.Mutex
	cur, max := 0, 0
	results := runConcurrentHooked(context.Background(), []int{1, 2, 3, 4, 5, 6}, 2,
		func(context.Context, int) (checker.CheckResponse, error) {
			time.Sleep(10 * time.Millisecond)
			return checker.CheckResponse{AppID: "a"}, nil
		},
		nil,
		nil,
		func(int) {
			mu.Lock()
			cur++
			if cur > max {
				max = cur
			}
			mu.Unlock()
		},
		func(int, checker.CheckResponse, error) {
			mu.Lock()
			cur--
			mu.Unlock()
		},
	)
	if len(results) != 6 {
		t.Fatalf("results=%d, want 6", len(results))
	}
	if max > 2 {
		t.Fatalf("并发数超过上限: max=%d", max)
	}
	if cur != 0 {
		t.Fatalf("onFinish 后活动数应归零: %d", cur)
	}
}

// 活动列表事件应为启动顺序的完整快照
func TestCheckActiveSnapshots(t *testing.T) {
	p := progress.NewProgress(0)
	<-p.Channel // 排掉 NewProgress 的 start
	active := newCheckActive(p)
	a := checkTask{id: 0, trackerName: "桌面", name: "A"}
	b := checkTask{id: 1, trackerName: "移动", name: "B"}
	active.start(a)
	active.start(b)
	active.finish(a)
	active.finish(b)

	want := [][]string{
		{"桌面：A"},
		{"桌面：A", "移动：B"},
		{"移动：B"},
		{},
	}
	for i, w := range want {
		select {
		case data := <-p.Channel:
			var evt struct {
				Step  string   `json:"step"`
				Items []string `json:"items"`
			}
			if err := json.Unmarshal([]byte(data), &evt); err != nil {
				t.Fatalf("事件 %d 解析失败: %v (%s)", i, err, data)
			}
			if evt.Step != "active" {
				t.Fatalf("事件 %d step=%q, want active", i, evt.Step)
			}
			if len(evt.Items) != len(w) {
				t.Fatalf("事件 %d items=%v, want %v", i, evt.Items, w)
			}
			for j := range w {
				if evt.Items[j] != w[j] {
					t.Fatalf("事件 %d items=%v, want %v", i, evt.Items, w)
				}
			}
		case <-time.After(time.Second):
			t.Fatalf("等待第 %d 条 active 事件超时", i)
		}
	}
}

// 取消后不再启动排队中的任务，且立即退出
func TestRunConcurrentHookedCancelStopsQueued(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var started atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		runConcurrentHooked(ctx, []int{1, 2, 3, 4, 5, 6, 7, 8}, 2,
			func(ctx context.Context, _ int) (checker.CheckResponse, error) {
				<-ctx.Done()
				return checker.CheckResponse{}, ctx.Err()
			},
			nil,
			nil,
			func(int) { started.Add(1) },
			nil,
		)
	}()
	deadline := time.Now().Add(time.Second)
	for started.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if started.Load() != 2 {
		t.Fatalf("前置条件失败: started=%d", started.Load())
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("取消后未及时退出")
	}
	if got := started.Load(); got != 2 {
		t.Errorf("取消后不应再启动排队任务: started=%d", got)
	}
}
