package render

import "testing"

func TestParseMode(t *testing.T) {
	for _, value := range []string{"voxel", "3d"} {
		if _, err := ParseMode(value); err != nil {
			t.Fatalf("ParseMode(%q): %v", value, err)
		}
	}
	if _, err := ParseMode("unknown"); err == nil {
		t.Fatal("expected an unknown renderer error")
	}
}
