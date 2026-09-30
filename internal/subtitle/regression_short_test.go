package subtitle

import "testing"

func TestShortDialoguePreserved(t *testing.T) {
	lines := buildOne(t, asr(0, .9, "Hi Yo", word(0, .2, "Hi"), word(.6, .9, "Yo")))
	if len(lines) != 1 || lines[0].SourceText != "Hi Yo" {
		t.Fatalf("short dialogue lost: %v", lines)
	}
}
