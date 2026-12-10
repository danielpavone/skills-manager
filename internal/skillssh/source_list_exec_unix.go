//go:build darwin || linux

package skillssh

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

type sourceListExec struct {
	*execCommand
	ctx context.Context
}

func newSourceListExec(ctx context.Context, command *exec.Cmd) *sourceListExec {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.WaitDelay = 2 * time.Second
	command.Cancel = sync.OnceValue(func() error {
		err := syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	})
	return &sourceListExec{execCommand: &execCommand{command}, ctx: ctx}
}

func (c *sourceListExec) Run() error {
	if err := c.Start(); err != nil {
		return err
	}
	// Keep watching while pipes drain, even if npx itself has already exited.
	stop := context.AfterFunc(c.ctx, func() { _ = c.Cancel() })
	err := c.Wait()
	if !stop() || c.ctx.Err() != nil {
		_ = c.Cancel()
		return c.ctx.Err()
	}
	if errors.Is(err, exec.ErrWaitDelay) {
		_ = c.Cancel()
	}
	return err
}
