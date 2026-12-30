package simulation

import (
	"bytes"
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	"encoding/gob"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSwarmChase(t *testing.T) {
	for _, k := range []protocol.EnemyKind{protocol.BoneRat, protocol.ExplodingSkull} {
		for _, mode := range []string{"still", "escape", "late", "chase", "turn", "dash", "wall"} {
			w, p, e := swarmFight(t, k)
			r := w.Dungeon.Room(e.RoomID)
			r.Bounds.Max.X = 100
			w.Dungeon.Props = nil
			if k == protocol.BoneRat && mode != "still" && mode != "escape" {
				p.Position.X = 2.15
			}
			if mode == "chase" || mode == "wall" {
				p.Position.X = 6
			}
			if mode == "wall" {
				p.Position.Y = r.Bounds.Max.Y - .6
				e.Position.Y = p.Position.Y
			}
			start := p.Position.Distance(e.Position)
			var warn uint64
			dashAt := uint64(6)
			if k == protocol.ExplodingSkull {
				dashAt = config.SkullTrackTicks + 2
			}
			for i := 0; i < 450; i++ {
				move := protocol.Vec2{}
				if k == protocol.BoneRat && (mode == "turn" || mode == "dash") && (warn == 0 || w.Tick < warn+3) || mode == "chase" || mode == "wall" || (mode == "late" || mode == "escape") && i > 0 {
					move.X = 1
				}
				if mode == "turn" && warn > 0 && (k == protocol.BoneRat && w.Tick >= warn+3 || k == protocol.ExplodingSkull && w.Tick >= warn+config.SkullTrackTicks) {
					move.Y = 1
				}
				if mode == "dash" && warn != 0 && w.Tick == warn+dashAt {
					p.Aim = protocol.Vec2{Y: 1}
					if err := w.dash(p); err != nil {
						t.Fatal(err)
					}
				}
				if err := w.ApplyInput(p.ID, protocol.Input{Sequence: uint32(i + 1), Move: move}); err != nil {
					t.Fatal(err)
				}
				w.Step(config.FixedDelta)
				if (mode == "chase" || mode == "turn") && (i%8 == 0 || e.ImpactTick != 0 || warn != 0) {
					saveSwarmFrame(t, w, string(k)+"-"+mode)
				}
				if warn == 0 && e.ImpactTick != 0 {
					warn = w.Tick
				}
				if e.Dead || warn != 0 && e.ImpactTick == 0 {
					break
				}
			}

			damage := p.Resources.MaxHP - p.Resources.HP
			want := e.Damage
			if mode == "turn" || mode == "dash" || k == protocol.BoneRat && mode == "escape" {
				want = 0
			}
			if damage != want || warn == 0 || p.Position.X >= 99 {
				t.Errorf("%s %s expected %v damage", k, mode, want)
			}
			t.Logf("%s %s %.1fm warn=%d end=%.2fs d=%.2fm dmg=%.0f", k, mode, start, warn, w.Time, p.Position.Distance(e.Position), damage)
			if os.Getenv("SWARM_TRACE") != "" && (mode == "chase" || mode == "turn") {
				for range 12 {
					swarmSteps(w, 1)
					saveSwarmFrame(t, w, string(k)+"-"+mode)
				}
			}
		}
	}
}

func saveSwarmFrame(t *testing.T, w *World, name string) {
	dir := os.Getenv("SWARM_TRACE")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	err := gob.NewEncoder(&buf).Encode(w.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, fmt.Sprintf("%s-%03d.gob", name, w.Tick)), buf.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
}
func TestMazeSwarmParty(t *testing.T) {
	compare := os.Getenv("DF_WAVES") != ""
	count := 1
	if compare {
		count = 5
	}
	for seed := int64(1); seed <= int64(count); seed++ {
		g, err := dungeon.GenerateMaze(seed)
		if err != nil {
			t.Fatal(err)
		}
		for _, party := range [][]protocol.ClassID{{protocol.Guardian}, {protocol.Ranger}, {protocol.Cleric}, {protocol.Guardian, protocol.Ranger, protocol.Cleric}} {
			for _, baseline := range []bool{false, true} {
				if baseline && !compare {
					continue
				}
				measureWaves(t, seed, g.Layout, party, baseline, compare)
			}
		}
	}
}

func TestSwarmSpacing(t *testing.T) {
	for _, distance := range []float32{0, .5, 1, 2, 6} {
		w, p, e := swarmFight(t, protocol.BoneRat)
		p.Position.X = distance
		start := p.Position
		var hits []uint64
		for range 120 {
			hp := p.Resources.HP
			swarmSteps(w, 1)
			if p.Resources.HP != hp {
				hits = append(hits, w.Tick)
			}
			if w.Tick >= 5 && e.Position.Distance(p.Position) < .829 || p.Position != start {
				t.Fatal(distance, w.Tick, e.Position, p.Position)
			}
			if distance == 1 && w.Tick%2 == 0 {
				saveSwarmFrame(t, w, "bite")
			}
		}
		if len(hits) < 2 || distance == 1 && hits[0] != 6 {
			t.Fatal(distance, hits)
		}
		t.Log(distance, hits)
	}
}

func TestSkullEscape(t *testing.T) {
	for _, delay := range []int{14, 17, 24} {
		for _, speed := range []float32{3, 5.2, 7} {
			w, p, e := swarmFight(t, protocol.ExplodingSkull)
			swarmSteps(w, 1+delay)
			point := e.SwarmPoint
			for !e.Dead && w.Tick < 40 {
				p.Position.Y += speed / 30
				swarmSteps(w, 1)
				if e.SwarmPoint != point {
					t.Fatal("tracking after lock")
				}
			}
			d := p.Position.Distance(e.Position)
			hit := p.Resources.HP < p.Resources.MaxHP
			if !e.Dead || hit != (d <= config.BlastRadius) || delay == 24 && !hit || delay <= 17 && speed >= 5.2 && hit {
				t.Fatal(delay, speed, d, hit)
			}
			t.Log(delay, speed, d, hit)
		}
	}
}

func TestSwarmReplay(t *testing.T) {
	if os.Getenv("SWARM_TRACE") == "" {
		t.Skip("capture")
	}
	for _, kind := range []protocol.EnemyKind{protocol.BoneRat, protocol.ExplodingSkull} {
		w, p, _ := swarmFight(t, kind)
		p.Position.X = 6
		for range 90 {
			swarmSteps(w, 1)
			if w.Tick%2 == 0 {
				saveSwarmFrame(t, w, string(kind))
			}
		}
	}
}
func measureWaves(t *testing.T, seed int64, layout dungeon.Layout, party []protocol.ClassID, baseline, compare bool) {
	w := layoutWorld(t, seed, layout)
	var r *dungeon.Room
	for _, room := range w.Dungeon.Rooms {
		if len(room.Waves) > 0 {
			r = room
			break
		}
	}
	if r == nil {
		t.Fatal("missing horde")
	}
	if baseline {
		for len(r.Waves) < 3 {
			r.Waves = append(r.Waves, r.Waves[0])
		}
		r.Waves = r.Waves[:3]
		for j, n := range []struct{ Rats, Skulls int }{{4, 0}, {5, 1}, {6, 2}} {
			plan := &r.Waves[j]
			plan.Kinds = nil
			plan.Count = [3]int{n.Rats + n.Skulls, n.Rats + n.Skulls, n.Rats + n.Skulls}
			for range n.Rats {
				plan.Kinds = append(plan.Kinds, protocol.BoneRat)
			}
			for range n.Skulls {
				plan.Kinds = append(plan.Kinds, protocol.ExplodingSkull)
			}
		}
	}
	var elapsed time.Duration
	door := w.Dungeon.Opening(w.Dungeon.Neighbors(r.ID)[0])
	for i, c := range party {
		id := protocol.EntityID(i + 1)
		if err := w.AddPlayer(id, string(c), c); err != nil {
			t.Fatal(err)
		}
		h := w.Players[id]
		h.Position = door.Position.Add(door.Inward.Mul(2))
		h.RoomID = r.ID
	}
	w.updateRoomActivation()
	var b battleSample
	heroes := w.sortedPlayers()
	var last, peakBytes, peakPackets int
	damage := make([]float32, len(r.Waves))
	dashes, ticks := make([]int, len(r.Waves)), make([]int, len(r.Waves))
	hp := func() float32 {
		var total float32
		for _, h := range heroes {
			total += h.Resources.HP
		}
		return total
	}
	for i := 0; i < 3600 && !w.Defeat && r.State == dungeon.RoomActive; i++ {
		for _, h := range heroes {
			b.bot(w, h, true)
			if h.Class == protocol.Guardian && h.AttackCooldown <= 0 {
				h.Input.Move = h.Aim
			}
			var a *Enemy
			for _, e := range w.Enemies {
				if e.fusing() && e.ImpactTick-w.Tick <= 21 && h.Position.Distance(e.SwarmPoint) < 2.9 && (a == nil || e.ImpactTick < a.ImpactTick) {
					a = e
				}
			}
			if a != nil {
				h.Input.Move = h.Position.Sub(a.SwarmPoint).Normalize()
				if !h.Dead && a.State == "dive" && a.ImpactTick-w.Tick <= 8 && w.dash(h) == nil {
					dashes[w.wave.Number-1]++
				}
			}
		}
		before := hp()
		wave := w.wave.Number - 1
		start := time.Now()
		w.Step(config.FixedDelta)
		elapsed += time.Since(start)
		ticks[wave]++
		damage[wave] += before - hp()
		if i%2 == 0 && seed == 1 {
			packets, err := protocol.EncodeSnapshotPackets(w.Snapshot())
			if err != nil {
				t.Fatal(err)
			}
			size := 0
			for _, p := range packets {
				size += len(p)
			}
			peakBytes = max(peakBytes, size)
			peakPackets = max(peakPackets, len(packets))
		}
		if int(w.wave.Number) > last {
			last = int(w.wave.Number)
		}
		if !compare && len(party) == 3 && last == len(r.Waves) && w.wave.Phase == protocol.WaveActive && w.Tick%2 == 0 {
			saveSwarmFrame(t, w, "maze")
		}
	}
	alive := 0
	for _, h := range heroes {
		if !h.Dead {
			alive++
		}
	}
	t.Log(seed, baseline, party, last, r.State, alive, w.Tick, damage, dashes, ticks, peakBytes, peakPackets, elapsed.Microseconds()/int64(w.Tick))
	if !w.Defeat && (last != len(r.Waves) || r.State != dungeon.RoomCleared) {
		t.Error("incomplete encounter")
	}
}

// Feed real attack snapshots into the client clock. Count repeats only between
// the first and last moving server ticks, excluding the stationary windup.
func TestSwarmNetworkMotion(t *testing.T) {
	for _, trial := range []struct {
		kind     protocol.EnemyKind
		distance float32
	}{{protocol.BoneRat, 1}, {protocol.BoneRat, 2.1}, {protocol.ExplodingSkull, 2.1}} {
		for _, fps := range []int{30, 60} {
			w, p, e := swarmFight(t, trial.kind)
			p.Position.X = trial.distance
			if trial.kind == protocol.BoneRat {
				p.Input.Move.X = 1
			}
			interp := view.NewInterpolator()
			per := fps / 30
			var last, held protocol.Vec2
			var from, to, frames, oldRepeats, repeats int
			for tick := 1; tick <= 34; tick++ {
				old := e.Position
				p.InputAge = 0
				swarmSteps(w, 1)
				if (e.State == "dive" || e.State == "pounce" || e.State == "exploded" || e.State == "recover") && e.Position.Distance(old) > .00001 {
					if from == 0 {
						from = tick - 1
					}
					to = tick
				}
				if tick%2 != 0 {
					continue
				}
				now := time.Unix(0, int64(tick)*int64(time.Second)/30)
				interp.Add(w.Snapshot(), now)
				for i := 0; i < 2*per; i++ {
					state := interp.Sample(1, now.Add(time.Duration(i)*time.Second/time.Duration(fps))).Enemies[0]
					if from > 0 && (tick-2)*per+i > from*per && (tick-2)*per+i <= to*per {
						frames++
						if state.Position.Distance(last) < .00001 {
							repeats++
						}
						if e.Position == held {
							oldRepeats++
						}
					}
					last, held = state.Position, e.Position
				}
			}
			t.Log(trial.kind, trial.distance, fps, frames, oldRepeats, repeats)
			if trial.distance == 1 && frames != config.RatShortFlightTicks*per {
				t.Fatal("short flight duration", frames)
			}
			if frames == 0 || repeats > 0 {
				t.Fatal("stalled flight")
			}
		}
	}
}
