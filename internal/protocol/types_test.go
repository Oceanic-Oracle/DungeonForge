package protocol

import "testing"

func TestParseClass(t *testing.T) {
	for _, value := range []string{"guardian", "ranger", "cleric"} {
		if _, err := ParseClass(value); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ParseClass("warlock"); err == nil {
		t.Fatal("accepted invalid class")
	}
}

func TestVecNormalizeIsBounded(t *testing.T) {
	v := Vec2{X: 100, Y: -100}.Normalize()
	if v.Length() < .999 || v.Length() > 1.001 {
		t.Fatalf("length %f", v.Length())
	}
	if (Vec2{}).Normalize() != (Vec2{}) {
		t.Fatal("zero vector changed")
	}
}
