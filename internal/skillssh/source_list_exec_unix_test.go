//go:build darwin || linux

package skillssh

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const pipeHoldingNpx FakeNpxExecutable = `/bin/sleep 30 &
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
	command, output := startPipeHoldingList(t, ctx, parentExit)
	finished := make(chan error, 1)
	go func() { finished <- command.Run() }()
	parent, descendant := awaitSourceChildPIDs(t, output)
	assertLivePipeHolder(t, parent, descendant, parentExit == "wait")
	return descendant, finished
}

func assertLivePipeHolder(t *testing.T, parent, descendant int, parentWaits bool) {
	t.Helper()
	t.Cleanup(func() {
		if t.Failed() && isSourceProcessRunning(descendant) {
			_ = syscall.Kill(descendant, syscall.SIGKILL)
		}
	})
	if !parentWaits {
		assertSourceProcessStopped(t, parent)
	}
	if !isSourceProcessRunning(descendant) {
		t.Fatal("fake descendant exited before cancellation")
	}
}

func startPipeHoldingList(t *testing.T, ctx context.Context, parentExit string) (InteractiveCommand, <-chan string) {
	t.Helper()
	pipeHoldingNpx.Install(t)
	t.Setenv("SKILLS_TEST_PARENT_EXIT", parentExit)
	command, err := (ExecFactory{}).NewSourceListCommand(ctx, t.TempDir(), []string{"skills", "add", "source", "--list"})
	if err != nil {
		t.Fatal(err)
	}
	output := &sourceListPIDOutput{line: make(chan string, 1)}
	command.SetStdout(output)
	command.SetStderr(io.Discard)
	return command, output.line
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
	for isSourceProcessRunning(pid) {
		if time.Now().After(deadline) {
			t.Fatalf("process %d is still running after group cancellation", pid)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func isSourceProcessRunning(pid int) bool {
	output, err := exec.Command("/bin/ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	state := strings.TrimSpace(string(output))
	return err == nil && state != "" && !strings.HasPrefix(state, "Z")
}
