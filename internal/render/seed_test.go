package render

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func TestSeedEditor(t *testing.T) {
	var e seedEditor
	for range 100 {
		old := e.value
		e.random()
		if n, err := parseSeed(e.value); err != "" || n == protocol.TrainingSeed {
			t.Fatal(e)
		}
		if old == e.value || len(e.value) < 8 || len(e.value) > 9 {
			t.Fatal(e)
		}
	}
	e.all = true
	e.insert("  15\n")
	e.erase()
	e.insert("5")
	if n, msg := parseSeed(e.value); n != 15 || msg != "" {
		t.Fatal(e)
	}
	for _, s := range []string{"", "0", "-0", "hi", "2.1", "1 2", "9223372036854775808", "-9223372036854775809"} {
		if _, msg := parseSeed(s); msg == "" {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"-9223372036854775808", "9223372036854775807", "-15"} {
		if _, msg := parseSeed(s); msg != "" {
			t.Fatal(s)
		}
	}
}
