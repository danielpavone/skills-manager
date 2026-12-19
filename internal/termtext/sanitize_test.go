package termtext

import "testing"

func TestSingleLineStripsANSIAndControlCharacters(t *testing.T) {
	raw := "\x1b[31mdanger\x1b[0m\x1b]52;c;Zm9v\x07\r\n\t\x00\x7f\u009bcatálogo — ok"
	got := SingleLine(raw)
	want := "danger   catálogo — ok"
	if got != want {
		t.Fatalf("SingleLine() = %q, want %q", got, want)
	}
}

func TestMultiLinePreservesNewlinesWhileStrippingANSIAndControls(t *testing.T) {
	raw := "\x1b[1mlinha 1\x1b[0m\r\nlinha 2\x00\x7f\x1b]0;title\x07"
	got := MultiLine(raw)
	want := "linha 1\nlinha 2"
	if got != want {
		t.Fatalf("MultiLine() = %q, want %q", got, want)
	}
}

func TestStripANSIRemovesEscapeSequences(t *testing.T) {
	got := StripANSI("\x1b[32mhello\x1b[0m")
	if got != "hello" {
		t.Fatalf("StripANSI() = %q, want %q", got, "hello")
	}
}
