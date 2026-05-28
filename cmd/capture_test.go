package cmd

import "testing"

func TestSanitizeTextRemovesNonPrintableRunes(t *testing.T) {
	got := sanitizeText("hello\x00\nworld\t")
	want := "hello\nworld\t"
	if got != want {
		t.Fatalf("sanitizeText() = %q, want %q", got, want)
	}
}
