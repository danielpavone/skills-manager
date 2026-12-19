package termtext

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

func StripANSI(value string) string {
	return ansi.Strip(value)
}

func SingleLine(value string) string {
	stripped := ansi.Strip(value)
	return strings.Map(sanitizeSingleLineRune, stripped)
}

func MultiLine(value string) string {
	stripped := ansi.Strip(strings.ReplaceAll(value, "\r\n", "\n"))
	return strings.Map(sanitizeMultiLineRune, stripped)
}

func sanitizeSingleLineRune(r rune) rune {
	if r == '\r' || r == '\n' || r == '\t' {
		return ' '
	}
	if isControlRune(r) {
		return -1
	}
	return r
}

func sanitizeMultiLineRune(r rune) rune {
	if r == '\n' || r == '\t' {
		return r
	}
	if isControlRune(r) {
		return -1
	}
	return r
}

func isControlRune(r rune) bool {
	return r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f)
}
