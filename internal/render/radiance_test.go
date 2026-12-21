package render

import (
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestFireAtlasEdgesAndFlow(t *testing.T) {
	pixels := flamePixels()
	var changed, hot int
	for y := range fh * 24 {
		for x := range fw * 8 {
			n := 4 * (y*8*fw + x)
			if x%fw == 0 || x%fw == fw-1 || y%fh == 0 || y%fh == fh-1 {
				if pixels[n+3] != 0 {
					t.Fatal("visible frame seam", x, y)
				}
			}
			if pixels[n+3] > 200 && pixels[n+1] > 220 {
				hot++
			}
			if x < fw && pixels[n+3] != pixels[n+4*fw+3] {
				changed++
			}
		}
	}
	if hot == 0 || changed == 0 {
		t.Fatal(hot, changed)
	}
}
func TestWaveOwnerAndClock(t *testing.T) {
	s := p.Snapshot{Tick: 120, Areas: []p.Area{{Owner: 1, Skill: p.Wave, CastTick: 120}}, LightPulses: []p.LightPulse{{Tick: 120, Skill: p.Wave, Foes: []p.LightContact{{ID: 6, At: p.Vec2{X: 1}}}}}}
	if waveGesture(s, 1) != 1 || waveGesture(s, 2) != 0 || recoil(s, 6).X <= 0 || recoil(s, 7).X != 0 {
		t.Fatal("wrong owner or contact")
	}
	s.Tick += 9
	if waveGesture(s, 1) != 0 || recoil(s, 6).X != 0 {
		t.Fatal("replayed impact")
	}
}
func TestSealClipsClosedDoor(t *testing.T) {
	d := dungeon.Standard()
	door := d.Doors["warrior_in"]
	c := p.Vec2{Y: 13}
	axis := p.Vec2{Y: 1}
	door.Closed = true
	if reach := sealLimit(d, c, axis, 2); reach >= 1 || reach <= 0 {
		t.Fatal(reach)
	}
	door.Closed = false
	if !door.Blocked() && sealLimit(d, c, axis, 2) != 2 {
		t.Fatal("open passage")
	}
}
