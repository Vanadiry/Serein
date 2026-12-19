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

// active 事件应为固定槽位快照：任务结束只清空自己的槽位，不移动其他槽位
func TestCheckActiveSlotsSnapshots(t *testing.T) {
	p := progress.NewProgress(0)
	<-p.Channel // 排掉 NewProgress 的 start
	active := newCheckActive(p, 2)
	a := checkTask{id: 0, trackerID: "t1", appID: "a", trackerName: "桌面", name: "A"}
	b := checkTask{id: 1, trackerID: "t2", appID: "b", trackerName: "移动", name: "B"}
	c := checkTask{id: 2, trackerID: "t3", appID: "c", trackerName: "移动", name: "C"}
	active.start(a, 0)
	active.start(b, 1)
	active.finish(a)
	active.start(c, 0)
	active.finish(b)
	active.finish(c)
	active.finish(a)

	type slot struct {
		Slot      int    `json:"slot"`
		ID        int    `json:"id"`
		TrackerID string `json:"tracker_id"`
		AppID     string `json:"app_id"`
		Label     string `json:"label"`
	}
	read := func() []*slot {
		t.Helper()
		select {
		case data := <-p.Channel:
			var evt struct {
				Step  string  `json:"step"`
				Slots []*slot `json:"slots"`
			}
			if err := json.Unmarshal([]byte(data), &evt); err != nil {
				t.Fatalf("事件解析失败: %v (%s)", err, data)
			}
			if evt.Step != "active" {
				t.Fatalf("step=%q, want active", evt.Step)
			}
			return evt.Slots
		case <-time.After(time.Second):
			t.Fatal("等待 active 事件超时")
			return nil
		}
	}
	check := func(got []*slot, want [2]int) {
		t.Helper()
		if len(got) != 2 {
			t.Fatalf("槽位数量=%d, want 2", len(got))
		}
		for i, id := range want {
			if id < 0 {
				if got[i] != nil {
					t.Fatalf("槽位 %d 应为空，实际 %+v", i, got[i])
				}
				continue
			}
			if got[i] == nil || got[i].ID != id || got[i].Slot != i {
				t.Fatalf("槽位 %d 期望 id=%d，实际 %+v", i, id, got[i])
			}
		}
	}

	// start a slot0
	got := read()
	check(got, [2]int{0, -1})
	if got[0].AppID != "a" || got[0].TrackerID != "t1" || got[0].Label != "桌面：A" {
		t.Errorf("槽位任务字段不完整: %+v", got[0])
	}
	// start b slot1
	check(read(), [2]int{0, 1})
	// finish a -> slot0 empty，slot1 不动
	check(read(), [2]int{-1, 1})
	// start c slot0 -> 复用空出的槽位，slot1 不动
	check(read(), [2]int{2, 1})
	// finish b -> slot0 仍为 c
	check(read(), [2]int{2, -1})
	// finish c -> 全空
	check(read(), [2]int{-1, -1})
	// 重复 finish 不应发事件
	select {
	case data := <-p.Channel:
		t.Fatalf("重复 finish 不应发送事件: %s", data)
	default:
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
