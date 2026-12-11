package folderdialog

import (
	"context"
	"errors"
	"testing"
)

func TestExecRunnerCapturesOutputAndExitCode(t *testing.T) {
	output, err := ExecRunner{}.Run(context.Background(), "/bin/sh", []string{"-c", "printf chosen; printf failure >&2; exit 3"})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	want := Output{Stdout: "chosen", Stderr: "failure", ExitCode: 3}
	if output != want {
		t.Fatalf("Run() = %#v, want %#v", output, want)
	}
}

func TestExecRunnerReturnsContextErrorWhenCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := ExecRunner{}.Run(ctx, "/bin/sh", []string{"-c", "exit 0"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v, want context.Canceled", err)
	}
}

func TestExecRunnerReportsMissingProgram(t *testing.T) {
	_, err := ExecRunner{}.Run(context.Background(), "/nonexistent/folder-dialog", nil)
	if err == nil {
		t.Fatal("Run() error = nil, want start failure")
	}
}
