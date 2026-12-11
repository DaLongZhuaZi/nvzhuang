package tryon

import (
	"context"
	"sync"
	"time"
)

// taskTTL 是生成任务在注册表里的最长存活时间：正常完成/失败/取消时立即删除，
// 此 TTL 只兜底处理 handler 异常退出导致登记残留的情况。生成本身最长约
// 300 秒（云端超时）+ 1 次重试，30 分钟留足余量。
const taskTTL = 30 * time.Minute

// generationTask 是登记在内存注册表里的一次进行中生成。
type generationTask struct {
	cancel    context.CancelFunc
	principal string
	createdAt time.Time
}

var taskRegistry = struct {
	mu    sync.Mutex
	tasks map[string]*generationTask
}{tasks: make(map[string]*generationTask)}

// RegisterGenerationTask 登记一次进行中的生成。taskID 由调用方生成（/tryon 的
// request_id），principal 用于取消时的归属校验。
func RegisterGenerationTask(taskID, principal string, cancel context.CancelFunc) {
	if taskID == "" || cancel == nil {
		return
	}
	now := time.Now()
	taskRegistry.mu.Lock()
	defer taskRegistry.mu.Unlock()
	for id, t := range taskRegistry.tasks {
		if now.Sub(t.createdAt) > taskTTL {
			delete(taskRegistry.tasks, id)
		}
	}
	taskRegistry.tasks[taskID] = &generationTask{cancel: cancel, principal: principal, createdAt: now}
}

// UnregisterGenerationTask 删除登记（正常完成/失败时调用）。已删除或不存在时无操作。
func UnregisterGenerationTask(taskID string) {
	if taskID == "" {
		return
	}
	taskRegistry.mu.Lock()
	defer taskRegistry.mu.Unlock()
	delete(taskRegistry.tasks, taskID)
}

// CancelGenerationTask 取消一次进行中的生成：仅登记时的 principal 能取消。
// 找到且归属一致时调用 cancel 并删除登记，返回 true；任务不存在、已完成或
// 不属于该 principal 时返回 false。实际的额度回补与历史留痕由进行中的
// /tryon handler 在观察到取消后统一处理，此处只负责中断模型调用。
func CancelGenerationTask(taskID, principal string) bool {
	if taskID == "" {
		return false
	}
	taskRegistry.mu.Lock()
	task, ok := taskRegistry.tasks[taskID]
	if !ok || task.principal != principal {
		taskRegistry.mu.Unlock()
		return false
	}
	delete(taskRegistry.tasks, taskID)
	taskRegistry.mu.Unlock()
	task.cancel()
	return true
}

// GenerationTaskCount 返回当前登记的任务数（仅测试用）。
func GenerationTaskCount() int {
	taskRegistry.mu.Lock()
	defer taskRegistry.mu.Unlock()
	return len(taskRegistry.tasks)
}
