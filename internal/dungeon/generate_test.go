package dungeon

import (
	"fmt"
	"reflect"
	"testing"
)

func TestGenerate(t *testing.T) {
	for _, seed := range []int64{0, 1, 42, -7} {
		a, e := Generate(seed)
		if e != nil || a.Fallback {
			t.Fatal(e, a.Rejections)
		}
		b, e := Generate(a.Seed)
		if e != nil || !reflect.DeepEqual(a, b) {
			t.Fatal(seed)
		}
		if seed == 0 && a.Seed != 1 {
			t.Fatal("zero")
		}
		d, _ := a.Layout.NewDungeon()
		_, h, e := d.Public().Encode()
		if e != nil {
			t.Fatal(e)
		}
		if seed == 42 && fmt.Sprintf("%x", h) != "2c394d1a40c4aa63e8bed78f5cddf83c252eb993be083181fe6b19f2c63b3c2f" {
			t.Fatalf("schema or generator drift %x", h)
		}
		for _, purpose := range []string{"geometry", "encounter", "route"} {
			expected := stream(seed, 0, 1, purpose).Uint64()
			decor := stream(seed, 0, 1, "decor")
			for range 100 {
				decor.Uint64()
			}
			if expected != stream(seed, 0, 1, purpose).Uint64() || expected == stream(seed, 0, 1, "decor").Uint64() {
				t.Fatal("coupled streams")
			}
		}
	}
	fail := func(int64, int) Layout { return Layout{} }
	g, e := generate(42, fail, StandardLayout)
	if e != nil || !g.Fallback || g.Attempt != 15 || len(g.Rejections) != 16 || g.Seed != 42 {
		t.Fatal(e, g.Rejections)
	}
	if _, e = generate(42, fail, func() Layout { return Layout{} }); e == nil {
		t.Fatal("invalid fallback")
	}
	g, e = generate(42, func(seed int64, i int) Layout {
		if i == 0 {
			return Layout{}
		}
		return assemble(seed, i)
	}, StandardLayout)
	if e != nil || g.Attempt != 1 || g.Fallback {
		t.Fatal(e)
	}
}
