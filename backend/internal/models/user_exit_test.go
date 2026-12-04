package models

import "testing"

func TestExitSlugAndLabel(t *testing.T) {
	nl := Node{Name: "Amsterdam-1", Region: "NL"}
	if got := ExitSlug(nl); got != "nl" {
		t.Fatalf("ExitSlug: got %q", got)
	}
	if got := ExitDisplayLabel(nl); got != "NL" {
		t.Fatalf("ExitDisplayLabel: got %q", got)
	}
}
