package render

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

type actualKingHitTape struct {
	world             *simulation.World
	snapshots         []protocol.Snapshot
	id                protocol.EntityID
	hitTick, missTick uint64
	initial, damaged  float32
}

func recordActualKingHit(t *testing.T) actualKingHitTape {
	t.Helper()
	w := morgraveTraining(t)
	hero := w.Players[1]
	hero.Position = w.Dungeon.Room("king").Bounds.Center().Add(protocol.Vec2{Y: 3})
	var s protocol.Snapshot
	for i := 0; i < 60; i++ {
		w.Step(config.FixedDelta)
		s = w.Snapshot()
		if s.King != nil {
			break
		}
	}
	if s.King == nil {
		t.Fatal("failed to enter actual training fight")
	}
	boss := w.Enemies[s.King.ID]
	hero.Position = boss.Position.Sub(protocol.Vec2{X: 1.55})
	hero.RoomID = boss.RoomID
	tape := actualKingHitTape{world: w, id: boss.ID, initial: boss.HP}
	record := func() {
		s := w.Snapshot()
		s.RunID = 1
		tape.snapshots = append(tape.snapshots, s)
	}
	for step := 0; step < 2; step++ {
		aim := boss.Position.Sub(hero.Position).Normalize()
		if step == 1 {
			aim = aim.Mul(-1)
		}
		hero.Aim, hero.Input.Aim = aim, aim
		start := w.Tick
		if err := w.ApplyAction(hero.ID, protocol.Action{Kind: protocol.ActionAttack, Epoch: w.Snapshot().Training.Epoch, Sequence: hero.LastActionSequence + 1}); err != nil {
			t.Fatal(err)
		}
		contact := start + uint64(math.Ceil(float64(config.SwordChain[step].Ticks)*.6-.0001))
		before := boss.HP
		hits := 0
		record()
		for j := 0; j < int(config.SwordChain[step].Ticks)+1; j++ {
			w.Step(config.FixedDelta)
			for _, h := range w.Snapshot().Hits {
				if h.Tick == w.Tick && h.TargetID == boss.ID && h.Sword != nil && h.Sword.Owner == hero.ID {
					hits++
					if h.Tick != contact {
						t.Fatal("wrong server blade tick", h.Tick, contact)
					}
				}
			}
			record()
		}
		if step == 0 {
			tape.hitTick, tape.damaged = contact, boss.HP
			if hits != 1 || math.Abs(float64(before-boss.HP-config.SwordChain[0].Damage)) > .001 {
				t.Fatal("real Guardian attack did not damage boss exactly once", hits, before, boss.HP)
			}
		} else {
			tape.missTick = contact
			if hits != 0 || boss.HP != before {
				t.Fatal("backwards blade falsely hit", hits, before, boss.HP)
			}
		}
	}
	return tape
}
func TestMorgraveActualGuardianDamageAndMiss(t *testing.T) { recordActualKingHit(t) }

func TestMorgraveActualGuardianContactFrames(t *testing.T) {
	dir := os.Getenv("DUNGEONFORGE_MORGRAVE_PLAYER_HITS")
	if dir == "" || os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL and export folder")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	tape := recordActualKingHit(t)
	w := tape.world
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(1100, 680, "Morgrave • real hero hit and miss")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	r := New()
	defer r.Close()
	m, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	r.InstallMap(1, m)
	r.Run.Mode, r.Run.Seed = "training", 15
	i := view.NewInterpolator()
	epoch := time.Unix(100, 0)
	done := map[string]bool{}
	for j, raw := range tape.snapshots {
		if j%2 != 0 {
			continue
		}
		now := epoch.Add(time.Duration(float64(raw.Tick) * float64(time.Second) / protocol.TickRate))
		i.Add(raw, now)
		for f := 0; f < 4; f++ {
			s := i.Sample(1, now.Add(time.Duration(f)*time.Second/60))
			s = i.KingWeaponPresentation(s)
			r.UpdateCamera(s, 1, 1./60)
			name := ""
			visibleHit := false
			for _, h := range s.Hits {
				if h.TargetID == tape.id && h.Sword != nil {
					visibleHit = true
				}
			}
			if s.SwarmTick >= float64(tape.hitTick)-1 && s.SwarmTick < float64(tape.hitTick) && !visibleHit {
				name = "before"
			}
			if s.SwarmTick >= float64(tape.hitTick) && s.SwarmTick < float64(tape.hitTick)+1 && visibleHit {
				name = "confirmed-hit"
			}
			if s.SwarmTick >= float64(tape.missTick) && s.SwarmTick < float64(tape.missTick)+1 {
				name = "true-miss"
			}
			// Render consecutive frames even off the export beats, so
			// hit pause and the animation mixer get the live cadence.
			r.Draw(s, 1, w.Players[1].Position, nil, func() {
				if name == "" || done[name] {
					return
				}
				rl.DrawRenderBatchActive()
				im := captureFramebuffer()
				defer rl.UnloadImage(im)
				if !rl.ExportImage(*im, filepath.Join(dir, fmt.Sprintf("morgrave-%s.png", name))) {
					t.Fatal("capture", name)
				}
				done[name] = true
			}, "")
		}
	}
	if len(done) != 3 {
		t.Fatal("did not capture actual hit + miss", done, tape.hitTick, tape.missTick)
	}
}
