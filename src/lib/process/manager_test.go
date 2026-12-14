package process

import (
	"context"
	"testing"
	"time"

	"github.com/lazebird/xlauncher/src/lib/config"
)

// TestStartAfterProcessExited 复现线上故障：backend 因端口冲突秒退（health
// check 失败路径），随后 GUI 点击「启动」再次调用 Start。旧实现中上一次
// 生命周期已 close(m.done)，本次健康检查失败路径再次 close(m.done) 会 panic
// 整个 launcher 进程。修复后第二次 Start 必须正常重建生命周期并返回错误。
func TestStartAfterProcessExited(t *testing.T) {
	// 用不存在的可执行文件，让 StartProcess 直接失败（同样会 close 旧 done）。
	mgr := NewManager(config.ProgramDef{
		ID:  "test",
		Cmd: "nonexistent-test-binary-404",
	}, nil)

	// 第一次启动：进程启动失败。
	if err := mgr.Start(context.Background()); err == nil {
		t.Fatal("第一次 Start 期望失败，实际成功")
	}
	if got := mgr.Status(); got != config.StatusStopped {
		t.Fatalf("第一次 Start 后状态 = %v, 期望 stopped", got)
	}

	// 第二次启动（模拟用户点击启动按钮）：不允许 panic 或挂起。
	done := make(chan error, 1)
	go func() {
		done <- mgr.Start(context.Background())
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("第二次 Start 期望失败，实际成功")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("第二次 Start 挂起未返回（done channel 泄漏）")
	}

	// Stop 在已停止状态必须幂等返回。
	if err := mgr.Stop(); err != nil {
		t.Fatalf("已停止状态调用 Stop 返回错误: %v", err)
	}
}
