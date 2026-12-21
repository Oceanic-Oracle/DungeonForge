package dungeon

import (
	"bytes"
	"crypto/sha256"
	"dungeonforge/internal/config"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

func TestHordePlan(t *testing.T) {
	g, err := Generate(42)
	if err != nil {
		t.Fatal(err)
	}
	d, err := g.Layout.NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	data, _, err := d.Public().Encode()
	if err != nil || bytes.Contains(data, []byte("Waves")) {
		t.Fatal("public plan", err)
	}
	for i, r := range d.Rooms {
		if len(r.Waves) == 0 {
			continue
		}
		t.Log("stage", (i+1)/2, r.ID, r.Name)
		private, _ := json.Marshal(r.Waves)
		if fmt.Sprintf("%x", sha256.Sum256(private)) != "f6f25721638d1a54ea8b160bcbac385476a23a8065e1a01f72623ea19ff61401" {
			t.Errorf("plan changed %x", sha256.Sum256(private))
		}
		r.Waves[0].Points[0] = r.Waves[0].Points[1]
		if _, err := Layout(*d).NewDungeon(); err == nil {
			t.Fatal("overlap accepted")
		}
		r.Waves[0].Kinds[0] = ""
		if err := validateCandidate(g.Layout, false); err != nil {
			t.Fatal("shared plan", err)
		}
		old := config.HordeWaves[0]
		defer func() { config.HordeWaves[0] = old }()
		config.HordeWaves[0].Rats++
		changed, err := Generate(42)
		if err != nil || changed.Layout.Rooms[i].Waves[0].Kinds == nil {
			t.Fatal(err)
		}
		changed.Layout.Rooms[i].Waves = g.Layout.Rooms[i].Waves
		if !reflect.DeepEqual(g, changed) {
			t.Fatal("wave count affected unrelated generation")
		}
		return
	}
	t.Fatal("missing horde")
}
