//go:build darwin || linux

package skillssh

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const pipeHoldingNpx FakeNpxExecutable = `exec 3>"$SKILLS_TEST_PARENT_FIFO"
/bin/sleep 30 3>&- &
printf '%s %s\n' "$$" "$!"
if [ "$SKILLS_TEST_PARENT_EXIT" = wait ]; then wait; else exit "$SKILLS_TEST_PARENT_EXIT"; fi`

type sourceListPIDOutput struct {
	buffer bytes.Buffer
	line   chan string
}

func (o *sourceListPIDOutput) Write(chunk []byte) (int, error) {
	length, err := o.buffer.Write(chunk)
	if line, _, ok := strings.Cut(o.buffer.String(), "\n"); ok {
		o.line <- line
		o.buffer.Reset()
	}
	return length, err
}

func TestCapturedListCancellationKillsDescendantAndDrainsPipes(t *testing.T) {
	for _, parentWaits := range []bool{true, false} {
		t.Run(fmt.Sprintf("parent_waits_%t", parentWaits), func(t *testing.T) {
			checkCapturedListCancellation(t, parentWaits)
		})
	}
}

func checkCapturedListCancellation(t *testing.T, parentWaits bool) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	parentExit := map[bool]string{true: "wait", false: "0"}[parentWaits]
	descendant, finished := runPipeHoldingList(t, ctx, parentExit)
	cancel()
	assertCanceledSourceList(t, finished)
	assertSourceProcessStopped(t, descendant)
}

func TestCapturedListCleansDescendantAfterExitError(t *testing.T) {
	descendant, finished := runPipeHoldingList(t, t.Context(), "7")
	select {
	case err := <-finished:
		var exited *exec.ExitError
		if !errors.As(err, &exited) || exited.ExitCode() != 7 {
			t.Fatalf("Run = %v, want ExitError with code 7", err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("captured list did not return after its parent exited with code 7")
	}
	assertSourceProcessStopped(t, descendant)
}

func runPipeHoldingList(t *testing.T, ctx context.Context, parentExit string) (int, <-chan error) {
	t.Helper()
	command, output, parentDone := startPipeHoldingList(t, ctx, parentExit)
	finished := make(chan error, 1)
	go func() { finished <- command.Run() }()
	_, descendant := awaitSourceChildPIDs(t, output)
	assertLivePipeHolder(t, descendant, parentExit == "wait", parentDone)
	return descendant, finished
}

func assertLivePipeHolder(t *testing.T, descendant int, parentWaits bool, parentDone <-chan struct{}) {
	t.Helper()
	t.Cleanup(func() {
		if t.Failed() && isDescendantRunning(descendant) {
			_ = syscall.Kill(descendant, syscall.SIGKILL)
		}
	})
	if !parentWaits {
		select {
		case <-parentDone:
		case <-time.After(time.Second):
			t.Fatal("parent process did not exit before cancellation")
		}
	}
	if !isDescendantRunning(descendant) {
		t.Fatal("fake descendant exited before cancellation")
	}
}

func startPipeHoldingList(t *testing.T, ctx context.Context, parentExit string) (InteractiveCommand, <-chan string, <-chan struct{}) {
	t.Helper()
	pipeHoldingNpx.Install(t)
	fifoPath := filepath.Join(t.TempDir(), "parent.fifo")
	if err := syscall.Mkfifo(fifoPath, 0600); err != nil {
		t.Fatalf("Mkfifo() error = %v", err)
	}
	parentDone := watchParentFIFO(t, fifoPath)
	t.Setenv("SKILLS_TEST_PARENT_FIFO", fifoPath)
	t.Setenv("SKILLS_TEST_PARENT_EXIT", parentExit)
	command, err := (ExecFactory{}).NewSourceListCommand(ctx, t.TempDir(), []string{"skills", "add", "source", "--list"})
	if err != nil {
		t.Fatal(err)
	}
	output := &sourceListPIDOutput{line: make(chan string, 1)}
	command.SetStdout(output)
	command.SetStderr(io.Discard)
	return command, output.line, parentDone
}

func watchParentFIFO(t *testing.T, fifoPath string) <-chan struct{} {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		file, err := os.OpenFile(fifoPath, os.O_RDONLY, 0)
		if err != nil {
			return
		}
		defer file.Close()
		_, _ = io.Copy(io.Discard, file)
	}()
	return done
}

func awaitSourceChildPIDs(t *testing.T, output <-chan string) (int, int) {
	t.Helper()
	select {
	case line := <-output:
		var parent, descendant int
		if _, err := fmt.Sscan(line, &parent, &descendant); err != nil || parent <= 1 || descendant <= 1 {
			t.Fatalf("fake output = %q, want parent and descendant PIDs: %v", line, err)
		}
		return parent, descendant
	case <-time.After(5 * time.Second):
		t.Fatal("fake did not start a descendant")
		return 0, 0
	}
}

func assertCanceledSourceList(t *testing.T, finished <-chan error) {
	t.Helper()
	select {
	case err := <-finished:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Run = %v, want context.Canceled", err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("captured list did not return after cancellation")
	}
}

func assertSourceProcessStopped(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for isDescendantRunning(pid) {
		if time.Now().After(deadline) {
			t.Fatalf("process %d is still running after group cancellation", pid)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func isDescendantRunning(pid int) bool {
	return !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
}
