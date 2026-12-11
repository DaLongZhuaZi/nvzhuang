package tryon

import (
	"context"
	"testing"
)

func TestGenerationTaskRegistry(t *testing.T) {
	if n := GenerationTaskCount(); n != 0 {
		t.Fatalf("registry not empty at start: %d", n)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	RegisterGenerationTask("task-1", "principal-a", cancel)
	if n := GenerationTaskCount(); n != 1 {
		t.Fatalf("count = %d, want 1", n)
	}
	// 归属不符不能取消。
	if CancelGenerationTask("task-1", "principal-b") {
		t.Fatal("other principal must not cancel the task")
	}
	if n := GenerationTaskCount(); n != 1 {
		t.Fatalf("count = %d, want 1 after failed cancel", n)
	}
	// 不存在的任务不能取消。
	if CancelGenerationTask("task-missing", "principal-a") {
		t.Fatal("missing task must not cancel")
	}
	// 归属一致可取消，且 cancel 函数被调用。
	if !CancelGenerationTask("task-1", "principal-a") {
		t.Fatal("owner should cancel the task")
	}
	if ctx.Err() == nil {
		t.Fatal("cancel func should have been called")
	}
	if n := GenerationTaskCount(); n != 0 {
		t.Fatalf("count = %d, want 0 after cancel", n)
	}
	// 已取消的任务再次取消返回 false（不重复操作）。
	if CancelGenerationTask("task-1", "principal-a") {
		t.Fatal("cancelled task must not cancel again")
	}
}

func TestGenerationTaskUnregister(t *testing.T) {
	_, cancel := context.WithCancel(context.Background())
	defer cancel()
	RegisterGenerationTask("task-2", "principal-a", cancel)
	UnregisterGenerationTask("task-2")
	if n := GenerationTaskCount(); n != 0 {
		t.Fatalf("count = %d, want 0 after unregister", n)
	}
	// 对不存在的 ID 调用 Unregister 不应 panic。
	UnregisterGenerationTask("task-2")
}
