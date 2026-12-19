package folderdialog

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

type FakeDialogRunner struct {
	output  Output
	err     error
	program string
	args    []string
	calls   int
}

func (f *FakeDialogRunner) Run(_ context.Context, program string, args []string) (Output, error) {
	f.calls++
	f.program = program
	f.args = append([]string(nil), args...)
	return f.output, f.err
}

type fakeEnvironment map[string]string

func (e fakeEnvironment) lookup(name string) string {
	return e[name]
}

func findInBin(name string) (string, error) {
	return "/usr/bin/" + name, nil
}

func missingProgram(name string) (string, error) {
	return "", errors.New("not found: " + name)
}

func TestMacDialogReturnsChosenFolderWithoutTrailingSlash(t *testing.T) {
	runner := &FakeDialogRunner{output: Output{Stdout: "/Users/alice/skills/\n"}}
	dialog := New(fakeEnvironment{}.lookup, findInBin, "darwin", runner)

	path, chosen, err := dialog.Choose(context.Background(), "/Users/alice")
	if err != nil || !chosen || path != "/Users/alice/skills" {
		t.Fatalf("Choose() = %q, %t, %v; want /Users/alice/skills chosen", path, chosen, err)
	}
	if !dialog.Available() || runner.program != "/usr/bin/osascript" || runner.args[len(runner.args)-1] != "/Users/alice" {
		t.Fatalf("program = %q, args = %q; want osascript with start folder last", runner.program, runner.args)
	}
}

func TestMacDialogTreatsUserCancelAsNotChosen(t *testing.T) {
	runner := &FakeDialogRunner{output: Output{ExitCode: 1, Stderr: "execution error: User canceled. (-128)"}}
	path, chosen, err := New(fakeEnvironment{}.lookup, findInBin, "darwin", runner).Choose(context.Background(), "/tmp")
	if err != nil || chosen || path != "" {
		t.Fatalf("Choose() = %q, %t, %v; want cancel without error", path, chosen, err)
	}
}

func TestMacDialogReportsScriptFailure(t *testing.T) {
	runner := &FakeDialogRunner{output: Output{ExitCode: 1, Stderr: "execution error: Can’t make file (-1700)"}}
	_, chosen, err := New(fakeEnvironment{}.lookup, findInBin, "darwin", runner).Choose(context.Background(), "/tmp")
	if err == nil || chosen || !strings.Contains(err.Error(), "-1700") {
		t.Fatalf("Choose() chosen = %t, error = %v; want error with stderr", chosen, err)
	}
}

func TestDialogReportsRunnerError(t *testing.T) {
	runner := &FakeDialogRunner{err: context.Canceled}
	_, chosen, err := New(fakeEnvironment{}.lookup, findInBin, "darwin", runner).Choose(context.Background(), "/tmp")
	if !errors.Is(err, context.Canceled) || chosen {
		t.Fatalf("Choose() chosen = %t, error = %v; want wrapped context.Canceled", chosen, err)
	}
}

func TestMacDialogIsUnavailableOverSSH(t *testing.T) {
	runner := &FakeDialogRunner{}
	dialog := New(fakeEnvironment{"SSH_CONNECTION": "10.0.0.1 22 10.0.0.2 22"}.lookup, findInBin, "darwin", runner)
	if dialog.Available() {
		t.Fatal("Available() = true, want false over SSH")
	}
	if _, chosen, err := dialog.Choose(context.Background(), "/tmp"); err == nil || chosen || runner.calls != 0 {
		t.Fatalf("Choose() chosen = %t, error = %v, runner calls = %d; want error without running", chosen, err, runner.calls)
	}
}

func TestDialogIsUnavailableWithoutProgram(t *testing.T) {
	if New(fakeEnvironment{}.lookup, missingProgram, "darwin", &FakeDialogRunner{}).Available() {
		t.Fatal("Available() = true, want false without osascript")
	}
	if New(fakeEnvironment{"DISPLAY": ":0"}.lookup, missingProgram, "linux", &FakeDialogRunner{}).Available() {
		t.Fatal("Available() = true, want false without zenity")
	}
}

func TestDialogIsUnavailableOnOtherSystems(t *testing.T) {
	if New(fakeEnvironment{"DISPLAY": ":0"}.lookup, findInBin, "freebsd", &FakeDialogRunner{}).Available() {
		t.Fatal("Available() = true, want false on freebsd")
	}
}

func TestLinuxDialogNeedsGraphicalSession(t *testing.T) {
	if New(fakeEnvironment{}.lookup, findInBin, "linux", &FakeDialogRunner{}).Available() {
		t.Fatal("Available() = true, want false without DISPLAY or WAYLAND_DISPLAY")
	}
	for _, variable := range []string{"DISPLAY", "WAYLAND_DISPLAY"} {
		if !New(fakeEnvironment{variable: "x"}.lookup, findInBin, "linux", &FakeDialogRunner{}).Available() {
			t.Fatalf("Available() = false, want true with %s", variable)
		}
	}
}

func TestLinuxDialogOpensZenityAtStartFolder(t *testing.T) {
	runner := &FakeDialogRunner{output: Output{Stdout: "/home/alice/skills\n"}}
	dialog := New(fakeEnvironment{"WAYLAND_DISPLAY": "wayland-0"}.lookup, findInBin, "linux", runner)

	path, chosen, err := dialog.Choose(context.Background(), "/home/alice")
	if err != nil || !chosen || path != "/home/alice/skills" {
		t.Fatalf("Choose() = %q, %t, %v; want /home/alice/skills chosen", path, chosen, err)
	}
	want := []string{"--file-selection", "--directory", "--filename=/home/alice/"}
	if runner.program != "/usr/bin/zenity" || !slices.Equal(runner.args, want) {
		t.Fatalf("program = %q, args = %q; want zenity %q", runner.program, runner.args, want)
	}
}

func TestLinuxDialogTreatsExitOneAsCancel(t *testing.T) {
	runner := &FakeDialogRunner{output: Output{ExitCode: 1}}
	path, chosen, err := New(fakeEnvironment{"DISPLAY": ":0"}.lookup, findInBin, "linux", runner).Choose(context.Background(), "/")
	if err != nil || chosen || path != "" {
		t.Fatalf("Choose() = %q, %t, %v; want cancel without error", path, chosen, err)
	}
	if runner.args[2] != "--filename=/" {
		t.Fatalf("args = %q, want root folder argument --filename=/", runner.args)
	}
}

func TestLinuxDialogReportsUnexpectedExit(t *testing.T) {
	runner := &FakeDialogRunner{output: Output{ExitCode: 5, Stderr: "timeout"}}
	_, _, err := New(fakeEnvironment{"DISPLAY": ":0"}.lookup, findInBin, "linux", runner).Choose(context.Background(), "/tmp")
	if err == nil || !strings.Contains(err.Error(), "5") {
		t.Fatalf("Choose() error = %v, want exit code 5", err)
	}
}

func TestDialogRejectsRelativeOutput(t *testing.T) {
	runner := &FakeDialogRunner{output: Output{Stdout: "\n"}}
	_, chosen, err := New(fakeEnvironment{"DISPLAY": ":0"}.lookup, findInBin, "linux", runner).Choose(context.Background(), "/tmp")
	if err == nil || chosen {
		t.Fatalf("Choose() chosen = %t, error = %v; want error for empty output", chosen, err)
	}
}

func TestAppleScriptSeparatesStartFolderWithDoubleDashAndZenityOmitsEmptyStart(t *testing.T) {
	macRunner := &FakeDialogRunner{output: Output{Stdout: "/tmp/chosen\n"}}
	_, _, err := New(fakeEnvironment{}.lookup, findInBin, "darwin", macRunner).Choose(context.Background(), "-e1+1")
	if err != nil {
		t.Fatalf("mac Choose() error = %v", err)
	}
	if len(macRunner.args) < 2 || macRunner.args[len(macRunner.args)-2] != "--" || macRunner.args[len(macRunner.args)-1] != "-e1+1" {
		t.Fatalf("mac args = %q, want -- before start folder", macRunner.args)
	}

	linuxRunner := &FakeDialogRunner{output: Output{Stdout: "/tmp/chosen\n"}}
	_, _, err = New(fakeEnvironment{"DISPLAY": ":0"}.lookup, findInBin, "linux", linuxRunner).Choose(context.Background(), "")
	if err != nil {
		t.Fatalf("linux Choose() error = %v", err)
	}
	want := []string{"--file-selection", "--directory"}
	if !slices.Equal(linuxRunner.args, want) {
		t.Fatalf("linux args = %q, want %q", linuxRunner.args, want)
	}
}
