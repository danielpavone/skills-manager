package folderdialog

import (
	"path/filepath"
	"strings"
)

const appleScriptCanceledCode = "-128"

type platformDialog struct {
	program    string
	arguments  func(start string) []string
	isCanceled func(Output) bool
}

func detectPlatform(env func(string) string, goos string) (platformDialog, bool) {
	if goos == "darwin" && env("SSH_CONNECTION") == "" {
		return appleScriptDialog(), true
	}
	if goos == "linux" && (env("DISPLAY") != "" || env("WAYLAND_DISPLAY") != "") {
		return zenityDialog(), true
	}
	return platformDialog{}, false
}

func appleScriptDialog() platformDialog {
	return platformDialog{program: "osascript", arguments: appleScriptArguments, isCanceled: isAppleScriptCanceled}
}

func appleScriptArguments(start string) []string {
	return []string{
		"-e", "on run argv",
		"-e", `return POSIX path of (choose folder with prompt "Selecione o repositório de skills" default location (POSIX file (item 1 of argv)))`,
		"-e", "end run",
		"--",
		start,
	}
}

func isAppleScriptCanceled(output Output) bool {
	return output.ExitCode == 1 && strings.Contains(output.Stderr, appleScriptCanceledCode)
}

func zenityDialog() platformDialog {
	return platformDialog{program: "zenity", arguments: zenityArguments, isCanceled: isZenityCanceled}
}

func zenityArguments(start string) []string {
	args := []string{"--file-selection", "--directory"}
	if strings.TrimSpace(start) == "" {
		return args
	}
	directory := strings.TrimSuffix(filepath.Clean(start), "/") + "/"
	return append(args, "--filename="+directory)
}

func isZenityCanceled(output Output) bool {
	return output.ExitCode == 1
}
