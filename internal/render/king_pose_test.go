package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"encoding/json"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image"
	"image/color"
	"image/png"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
)

func TestKingFrontAtWall(t *testing.T) {
	floor := dungeon.Rect{Max: protocol.Vec2{X: 10, Y: 10}}
	a, b, ok := clipKingLine(protocol.Vec2{X: 8, Y: 1}, protocol.Vec2{X: 10, Y: -1}, floor)
	if !ok || a.X != 8 || b.X != 9 || b.Y != 0 {
		t.Fatal(a, b, ok)
	}
}
func TestKingContactPose(t *testing.T) {
	for _, a := range []protocol.KingAction{protocol.Sweep, protocol.Shockwave, protocol.Ritual, protocol.Roar, protocol.Pull, protocol.Hook, protocol.Shoulder} {
		k := &protocol.KingState{Action: a, Start: 40, End: 70}
		s := protocol.Snapshot{King: k, Tick: 70}
		before := kingPose(s)
		k.LastAction, k.Contact, k.Action, k.Start, k.End = a, 70, protocol.Recover, 70, 100
		after := kingPose(s)
		if rl.Vector3Distance(before.along(kingBlade), after.along(kingBlade)) > .001 {
			t.Fatal("jump", a, before, after)
		}
		if a == protocol.Sweep && after.axis.Z < .999 {
			t.Fatal("off centre")
		}
		if a == protocol.Shockwave && after.along(kingBlade).Y > .06 {
			t.Fatal("above floor")
		}
		for frame := 0; frame < 60; frame++ {
			s.Tick = 70 + uint64(frame/2)
			s.FrameOffset = float32(frame%2) / 60
			p := kingPose(s)
			if a == protocol.Ritual && frame < 26 && p.axis.Y > -.99 {
				t.Fatal("false sweep")
			}
			if frame%2 == 0 {
				data, err := json.Marshal(s)
				if err != nil {
					t.Fatal(err)
				}
				var fresh protocol.Snapshot
				if err = json.Unmarshal(data, &fresh); err != nil {
					t.Fatal(err)
				}
				if kingPose(fresh) != p {
					t.Fatal("reconnect pose", a, frame)
				}
			}
		}
	}
}
func TestKingMeshAxes(t *testing.T) {
	for _, voxel := range []bool{false, true} {
		parts := forgeKing(voxel)
		if dir := os.Getenv("KING_EXPORT"); dir != "" {
			if err := os.MkdirAll(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if !voxel {
				exportPatina(t, dir)
			}
			name := "morgrave-3d.obj.gz"
			if voxel {
				name = "morgrave-voxel.obj.gz"
			}
			exportSculptures(t, filepath.Join(dir, name), parts[:], []string{"cuirass", "helm", "skull", "diadem", "tine", "pauldron", "limb", "gauntlet", "boot", "mantle", "sword", "cracks", "reliquary", "soul"})
		}
		for i, m := range parts {
			if len(m.vertices) == 0 || len(m.vertices)*2 != len(m.texcoords)*3 || len(m.paint) != 2*len(m.texcoords) {
				t.Fatal(voxel, i)
			}
		}
	}
	for _, axis := range []point3{v3(0, -1, 0), v3(0, 0, 1), v3(-1, 0, 0)} {
		p := royalPose{axis: axis, grip: v3(1, 2, 3)}
		if rl.Vector3Transform(v3(0, 2, 0), kingAxis(p.grip, axis, 1, 1)) != p.along(2) {
			t.Fatal("blade axis")
		}
	}
}
func TestKingFrameRates(t *testing.T) {
	k := &protocol.KingState{Action: protocol.Sweep, Start: 30, End: 30 + config.KingSweepTicks}
	for _, fps := range []int{30, 60} {
		last := -math.Pi
		for i := 0; i <= config.KingSweepTicks*fps/30; i++ {
			s := protocol.Snapshot{King: k, Tick: 30 + uint64(i*30/fps), FrameOffset: float32(i*30%fps) / float32(fps*30)}
			p := kingPose(s)
			// The swing now starts behind the shoulder. X reverses at
			// ninety degrees, while the actual heading keeps increasing.
			heading := math.Atan2(float64(p.axis.X), float64(p.axis.Z))
			if s.Tick > 49 && heading < last {
				t.Fatal("reversed sweep", fps, i)
			}
			last = heading
		}
		if last < -.001 || last > .001 {
			t.Fatal("missed contact", fps, last)
		}
	}
}

func TestKingDragAndFollowThrough(t *testing.T) {
	k := &protocol.KingState{Action: protocol.Approach, Start: 60, End: 105}
	for i := 0; i <= 90; i++ {
		p := kingPose(protocol.Snapshot{King: k, Tick: 60 + uint64(i/2), FrameOffset: float32(i%2) / 60})
		tip := p.along(kingBlade)
		if tip.Z > -.9 || tip.Y < .03 || tip.Y > .06 {
			t.Fatal("point lost floor contact", i, tip)
		}
	}
	k.Action, k.Start, k.End = protocol.Sweep, 105, 132
	pose := func(tick uint64) royalPose { return kingPose(protocol.Snapshot{King: k, Tick: tick}) }
	wind, hit := pose(121), pose(132)
	k.Action, k.LastAction, k.Contact, k.Start, k.End = protocol.Recover, protocol.Sweep, 132, 132, 162
	follow := pose(141)
	if wind.axis.Z >= 0 || follow.axis.Z >= 0 || wind.twist >= -1 || follow.twist <= 1 || math.Abs(float64(hit.along(kingBlade).Z-config.KingSweepRadius)) > .025 {
		t.Fatal(wind, hit, follow)
	}
}

// Deterministic UV strips. Colour comes from the vertex paint.
func exportPatina(t *testing.T, dir string) {
	texture := image.NewRGBA(image.Rect(0, 0, 512, 256))
	rng := rand.New(rand.NewPCG(26, 15))
	for y := 0; y < 256; y++ {
		for x := 0; x < 512; x++ {
			v := uint8(232 + rng.IntN(24))
			c := color.RGBA{R: v, G: v, B: v, A: 255}
			switch x / 128 {
			case 0:
				if (y+x/9)%47 == 0 {
					c.R -= 46
					c.G -= 31
					c.B -= 21
				}
			case 1:
				if (x/6+y/5)%13 == 0 {
					c.R -= 69
					c.G -= 22
				}
			case 2:
				if (x/3+y/3)%2 == 0 {
					c.R -= 36
					c.G -= 42
					c.B -= 32
				}
			case 3:
				if (x+y/7)%23 == 0 {
					c.G -= 32
					c.B -= 68
				}
			}
			texture.SetRGBA(x, y, c)
		}
	}
	f, err := os.Create(filepath.Join(dir, "patina.png"))
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(f, texture)
	if closeErr := f.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil {
		t.Fatal(err)
	}
}
