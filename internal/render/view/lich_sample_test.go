package view

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"testing"
	"time"
)

func TestLichTeleportAtContactAndBufferedCast(t *testing.T) {
	now := time.Now()
	origin, target := protocol.Vec2{X: 2, Y: 3}, protocol.Vec2{X: 8, Y: -2}
	old := &protocol.LichState{ID: 9, Phase: 1, Action: protocol.LichTeleport, Start: 20, End: 41, Origin: origin, Target: target}
	newer := &protocol.LichState{ID: 9, Phase: 1, Action: protocol.LichRecover, LastAction: protocol.LichTeleport, Start: 41, End: 55, Contact: 41, Origin: origin, Target: target}
	i := NewInterpolator()
	i.Add(protocol.Snapshot{Tick: 40, RunID: 1, Lich: old, Enemies: []protocol.EnemyState{{Kind: protocol.Lich, ID: 9, Position: origin}}}, now)
	i.Add(protocol.Snapshot{Tick: 44, RunID: 1, Lich: newer, Enemies: []protocol.EnemyState{{Kind: protocol.Lich, ID: 9, Position: target}}}, now)
	for _, tc := range []struct {
		d   time.Duration
		pos protocol.Vec2
		act protocol.LichAction
	}{
		{0, origin, protocol.LichTeleport}, {20 * time.Millisecond, origin, protocol.LichTeleport}, {50 * time.Millisecond, target, protocol.LichRecover}, {150 * time.Millisecond, target, protocol.LichRecover},
	} {
		s := i.Sample(1, now.Add(tc.d))
		if s.Lich == nil || s.Lich.Action != tc.act || s.Enemies[0].Position != tc.pos {
			t.Fatalf("teleport at %v: got state %+v and position %+v, want %s %+v", tc.d, s.Lich, s.Enemies[0].Position, tc.act, tc.pos)
		}
	}
	if old.Action != protocol.LichTeleport || newer.Action != protocol.LichRecover {
		t.Fatal("mutated packet")
	}
}

func TestLichZonesBufferedLifetime(t *testing.T) {
	q := protocol.LichZone{Kind: protocol.LichCurse, Start: 10, Impact: 20, End: 42, Position: protocol.Vec2{X: 3}, Radius: 2}
	r := protocol.LichZone{Kind: protocol.LichCollapse, Start: 41, Impact: 71, Position: protocol.Vec2{X: 6}, Radius: 3}
	old := &protocol.LichState{ID: 1, Zones: []protocol.LichZone{q}}
	next := &protocol.LichState{ID: 1, Zones: []protocol.LichZone{r}}
	for _, tc := range []struct {
		tick float64
		n    int
		kind protocol.LichAction
	}{{40, 1, protocol.LichCurse}, {41.5, 2, protocol.LichCollapse}, {42, 1, protocol.LichCollapse}, {99, 1, protocol.LichCollapse}} {
		z := sampleLichZones(old, next, tc.tick, 44)
		if len(z) != tc.n || z[0].Kind != tc.kind {
			t.Fatalf("tick %g: %+v", tc.tick, z)
		}
	}
}

func TestLichCancelledCueAndPersistentZoneEndAtSeam(t *testing.T) {
	old := &protocol.LichState{Start: 30, Action: protocol.LichCurse, Phase: 1, Zones: []protocol.LichZone{
		{Kind: protocol.LichCurse, Start: 30, Impact: 55, End: 70, Radius: 2},
		{Kind: protocol.LichCollapse, Start: 15, Impact: 20, End: 0, Radius: 3},
	}}
	next := &protocol.LichState{Start: 40, Action: protocol.LichCrystals, Phase: 2}
	for _, tc := range []struct {
		tick float64
		want int
	}{{39.9, 2}, {40, 0}, {42, 0}} {
		if got := sampleLichZones(old, next, tc.tick, 42); len(got) != tc.want {
			t.Fatalf("tick %g: %+v", tc.tick, got)
		}
	}
}

func TestLichTeleportMissingRecoveryPacket(t *testing.T) {
	origin, target := protocol.Vec2{X: 1}, protocol.Vec2{X: 9}
	old := protocol.Snapshot{Tick: 20, RunID: 1, Lich: &protocol.LichState{ID: 1, Action: protocol.LichTeleport, Start: 15, End: 31, Origin: origin, Target: target}, Enemies: []protocol.EnemyState{{Kind: protocol.Lich, ID: 1, Position: origin}}}
	newer := protocol.Snapshot{Tick: 66, RunID: 1, Lich: &protocol.LichState{ID: 1, Action: protocol.LichVolley, Start: 60, End: 85}, Enemies: []protocol.EnemyState{{Kind: protocol.Lich, ID: 1, Position: target}}}
	for _, tc := range []struct {
		tick float64
		want protocol.Vec2
	}{{30.5, origin}, {31, target}, {50, target}} {
		out := newer
		out.SwarmTick = tc.tick
		out.Enemies = interpolateEnemies(old.Enemies, newer.Enemies, float32((tc.tick-20)/46), 20, 66)
		sampleLich(old, newer, &out, 0)
		if out.Enemies[0].Position != tc.want {
			t.Fatalf("tick %g: %+v", tc.tick, out.Enemies[0].Position)
		}
	}
}

func TestLichTurnsSmoothlyTowardLockedCue(t *testing.T) {
	origin := protocol.Vec2{X: 3, Y: 7}
	from, to := protocol.Vec2{X: -1}, protocol.Vec2{X: 1}
	old := protocol.Snapshot{Tick: 100, Lich: &protocol.LichState{ID: 1, Phase: 3, Action: protocol.LichRecover, Start: 92, End: 101, Direction: from}, Enemies: []protocol.EnemyState{{Kind: protocol.Lich, ID: 1, Position: origin, Aim: origin.Add(from)}}}
	next := protocol.Snapshot{Tick: 102, Lich: &protocol.LichState{ID: 1, Phase: 3, Action: protocol.LichVolley, Start: 101, End: 115, Direction: to}, Enemies: []protocol.EnemyState{{Kind: protocol.Lich, ID: 1, Position: origin, Aim: origin.Add(to)}}}
	for _, tc := range []struct {
		tick float64
		x    float32
	}{{100, -1}, {101, 0}, {102, 1}} {
		out := next
		out.SwarmTick = tc.tick
		out.Enemies = interpolateEnemies(old.Enemies, next.Enemies, float32((tc.tick-100)/2), 100, 102)
		sampleLich(old, next, &out, float32((tc.tick-100)/2))
		dir := out.Enemies[0].Aim.Sub(origin)
		if abs := dir.Length() - 1; abs > .0001 || abs < -.0001 || dir.X-tc.x > .0001 || dir.X-tc.x < -.0001 || out.Enemies[0].Position != origin {
			t.Fatal("turn snapped, collapsed or translated", tc, dir, out.Enemies[0].Position)
		}
		want := from
		if tc.tick >= 101 {
			want = to
		}
		if out.Lich.Direction != want {
			t.Fatal("display turn changed authoritative locked spell aim", out.Lich.Direction, want)
		}
	}
}

func TestLichGlideAnalyticAtPacketSeams(t *testing.T) {
	k := protocol.LichState{ID: 1, Phase: 3, Action: protocol.LichGlide, Start: 100, End: 120, Origin: protocol.Vec2{X: 2, Y: 3}, Target: protocol.Vec2{X: 5, Y: 3}, Direction: protocol.Vec2{X: 1}}
	actor := func(tick float64) protocol.EnemyState {
		p, v := lichGlideAt(&k, tick)
		return protocol.EnemyState{ID: 1, Kind: protocol.Lich, Position: p, Velocity: v, Aim: p.Add(protocol.Vec2{Y: 1})}
	}
	at := func(a, b protocol.Snapshot, tick float64) protocol.EnemyState {
		out := b
		out.SwarmTick = tick
		out.Enemies = interpolateEnemies(a.Enemies, b.Enemies, float32((tick-float64(a.Tick))/float64(b.Tick-a.Tick)), a.Tick, b.Tick)
		sampleLich(a, b, &out, 0)
		return out.Enemies[0]
	}
	idle := k
	idle.Action, idle.Start, idle.End = protocol.LichIdle, 95, 100
	cast := k
	cast.Action, cast.Start, cast.End, cast.Direction = protocol.LichVolley, 120, 134, protocol.Vec2{Y: 1}
	for _, tc := range []struct {
		a, b        protocol.Snapshot
		first, last float64
	}{
		{protocol.Snapshot{Tick: 99, Lich: &idle, Enemies: []protocol.EnemyState{actor(99)}}, protocol.Snapshot{Tick: 102, Lich: &k, Enemies: []protocol.EnemyState{actor(102)}}, 99, 102},
		{protocol.Snapshot{Tick: 106, Lich: &k, Enemies: []protocol.EnemyState{actor(106)}}, protocol.Snapshot{Tick: 112, Lich: &k, Enemies: []protocol.EnemyState{actor(112)}}, 106, 112},
		{protocol.Snapshot{Tick: 118, Lich: &k, Enemies: []protocol.EnemyState{actor(118)}}, protocol.Snapshot{Tick: 122, Lich: &cast, Enemies: []protocol.EnemyState{actor(122)}}, 118, 122},
	} {
		for _, fps := range []float64{30, 60, 120, 144} {
			for tick := tc.first; tick <= tc.last; tick += protocol.TickRate / fps {
				e := at(tc.a, tc.b, tick)
				want, vel := lichGlideAt(&k, tick)
				if e.Position.Distance(want) > .0001 || e.Velocity.Distance(vel) > .0001 {
					t.Fatal("glide stepped or ignored exact eased velocity", tick, e, want, vel)
				}
				if tc.a.Lich.Action == protocol.LichGlide && tc.b.Lich.Action == protocol.LichGlide && e.Aim.Sub(e.Position).Distance(protocol.Vec2{Y: 1}) > .0001 {
					t.Fatal("looked along strafe instead of toward hero", e.Aim, e.Position)
				}
			}
		}
	}
	// Blocked glide must not interpolate the obsolete planned Target.
	old, latest := actor(108), actor(120)
	latest.Position = old.Position.Add(protocol.Vec2{X: .10})
	latest.Velocity = protocol.Vec2{}
	for tick := 108.; tick <= 120; tick += .2 {
		p, _ := sampleLichMovement(&k, &cast, old, latest, tick, 108, 120)
		if p.X > latest.Position.X+.0001 || p.X < old.Position.X-.0001 {
			t.Fatal("blocked glide predicted through wall", tick, p, latest.Position)
		}
	}
}

func TestLichTeleportMissingPacketThenGlide(t *testing.T) {
	tele := protocol.LichState{ID: 1, Action: protocol.LichTeleport, Start: 90, End: 100, Origin: protocol.Vec2{X: 1}, Target: protocol.Vec2{X: 11}}
	glide := protocol.LichState{ID: 1, Action: protocol.LichGlide, Start: 110, End: 110 + config.LichGlideDuration(1), Origin: tele.Target, Target: tele.Target.Add(protocol.Vec2{Y: 3})}
	p, v := lichGlideAt(&glide, 114)
	old := protocol.EnemyState{ID: 1, Kind: protocol.Lich, Position: tele.Origin}
	latest := protocol.EnemyState{ID: 1, Kind: protocol.Lich, Position: p, Velocity: v}
	for _, tick := range []float64{99.9, 100, 105, 110, 110.5, 113.1, 114} {
		want, wv := lichGlideAt(&glide, tick)
		if tick < 100 {
			want, wv = tele.Origin, protocol.Vec2{}
		}
		got, gv := sampleLichMovement(&tele, &glide, old, latest, tick, 99, 114)
		if got.Distance(want) > .0001 || gv.Distance(wv) > .0001 {
			t.Fatal("teleport/contact glide seam", tick, got, gv, want, wv)
		}
	}
}

func TestLichBindingsAndRealAnchorLifetime(t *testing.T) {
	anchor := protocol.EnemyState{ID: 5, Kind: protocol.LichAnchor, Position: protocol.Vec2{X: 7}, HP: 45, MaxHP: 45}
	boss := protocol.EnemyState{ID: 1, Kind: protocol.Lich}
	idle := protocol.LichState{ID: 1, Action: protocol.LichIdle, Start: 30, End: 40}
	thread := protocol.LichState{ID: 1, Action: protocol.LichThread, Start: 40, End: 134, Thread: &protocol.LichThreadState{Anchor: 5, Position: anchor.Position, Start: 40, Active: 64, End: 134}}
	old := protocol.Snapshot{Tick: 39, Lich: &idle, Enemies: []protocol.EnemyState{boss}}
	newer := protocol.Snapshot{Tick: 42, Lich: &thread, Enemies: []protocol.EnemyState{boss, anchor}}
	at := func(a, b protocol.Snapshot, tick float64) protocol.Snapshot {
		out := b
		out.SwarmTick = tick
		out.Enemies = interpolateEnemies(a.Enemies, b.Enemies, float32((tick-float64(a.Tick))/float64(b.Tick-a.Tick)), a.Tick, b.Tick)
		sampleLich(a, b, &out, 0)
		return out
	}
	for _, tc := range []struct {
		tick   float64
		anchor bool
	}{{39.9, false}, {40, true}, {41, true}} {
		s := at(old, newer, tc.tick)
		if (s.Lich.Thread != nil) != tc.anchor || (len(s.Enemies) == 2) != tc.anchor {
			t.Fatal("anchor wasn't tied to real spawn tick", tc, s.Lich, s.Enemies)
		}
	}
	// Anchor killed in mid-thread; the old live anchor remains until the
	// actual recovery/death, not the receipt of the confirming packet.
	dead := anchor
	dead.Dead, dead.PhaseTick, dead.HP = true, 80, 0
	recover := thread
	recover.Action, recover.LastAction, recover.Start, recover.End, recover.Thread = protocol.LichRecover, protocol.LichThread, 80, 100, nil
	old.Tick, old.Lich, old.Enemies = 78, &thread, []protocol.EnemyState{boss, anchor}
	newer.Tick, newer.Lich, newer.Enemies = 82, &recover, []protocol.EnemyState{boss, dead}
	for _, tc := range []struct {
		tick float64
		live bool
	}{{79.9, true}, {80, false}, {81, false}} {
		s := at(old, newer, tc.tick)
		if (s.Lich.Thread != nil) != tc.live || (len(s.Enemies) == 2 && !s.Enemies[1].Dead) != tc.live {
			t.Fatal("cancelled thread/anchor on wrong tick", tc, s.Lich, s.Enemies)
		}
	}
	// A hand's harmless tail persists after the physical cast recovers.
	grasp := protocol.LichState{ID: 1, Action: protocol.LichGrasp, Start: 140, End: 191, Hand: &protocol.LichHandState{Start: 140, Release: 167, Finish: 191, End: 199}}
	graspRest := grasp
	graspRest.Action, graspRest.Start, graspRest.End = protocol.LichRecover, 191, 210
	old.Tick, old.Lich, old.Enemies = 190, &grasp, []protocol.EnemyState{boss}
	newer.Tick, newer.Lich, newer.Enemies = 200, &graspRest, []protocol.EnemyState{boss}
	for _, tc := range []struct {
		tick float64
		live bool
	}{{190.5, true}, {191, true}, {198.9, true}, {199, false}} {
		s := at(old, newer, tc.tick)
		if (s.Lich.Hand != nil) != tc.live {
			t.Fatal("hand tail ended before its real lifecycle", tc, s.Lich)
		}
	}
	if thread.Thread.Anchor != 5 || grasp.Hand.End != 199 {
		t.Fatal("mutated server binding")
	}
}

func TestLichThreadMotionIsNotTeleport(t *testing.T) {
	k := protocol.LichState{Action: protocol.LichThread, Start: 100, End: 194, Thread: &protocol.LichThreadState{Start: 100, Active: 124, End: 194}}
	old := protocol.EnemyState{Position: protocol.Vec2{X: 4, Y: 5}, Velocity: protocol.Vec2{X: 1, Y: 1}}
	latest := protocol.EnemyState{Position: protocol.Vec2{X: 4.20, Y: 5.25}, Velocity: protocol.Vec2{X: 1.6, Y: 1.8}}
	for _, fps := range []float64{30, 60, 120, 144} {
		for tick := 140.; tick <= 142; tick += protocol.TickRate / fps {
			p, v := sampleLichMovement(&k, &k, old, latest, tick, 140, 142)
			f := float32((tick - 140) / 2)
			if p.Distance(lerp(old.Position, latest.Position, f)) > .0001 || v.Distance(lerp(old.Velocity, latest.Velocity, f)) > .0001 {
				t.Fatal("thread snapped rather than tracking glide", tick, p, v)
			}
		}
	}
}

func TestLichDeletedAnchorLivesUntilFractionalLethalContact(t *testing.T) {
	k := protocol.LichState{ID: 1, Action: protocol.LichThread, Start: 40, End: 130, Thread: &protocol.LichThreadState{Anchor: 5, Start: 40, Active: 64, End: 130}}
	boss := protocol.EnemyState{ID: 1, Kind: protocol.Lich}
	anchor := protocol.EnemyState{ID: 5, Kind: protocol.LichAnchor, HP: 24, MaxHP: 62}
	a := protocol.Snapshot{Tick: 78, Lich: &k, Enemies: []protocol.EnemyState{boss, anchor}}
	end := k
	end.Action, end.LastAction, end.Start, end.Thread = protocol.LichRecover, protocol.LichThread, 80, nil
	b := protocol.Snapshot{Tick: 82, Lich: &end, Enemies: []protocol.EnemyState{boss}, Hits: []protocol.HitEffect{{TargetID: 5, Tick: 80, BossLead: .25, Damage: 24}}}
	for _, tc := range []struct {
		tick  float64
		alive bool
	}{{79.749, true}, {79.75, false}, {80, false}} {
		out := b
		out.SwarmTick = tc.tick
		out.Enemies = interpolateEnemies(a.Enemies, b.Enemies, .5, a.Tick, b.Tick)
		sampleLich(a, b, &out, .5)
		if (out.Lich.Thread != nil) != tc.alive || (len(out.Enemies) == 2) != tc.alive {
			t.Fatal("deleted anchor did not follow lethal contact", tc, out.Lich, out.Enemies)
		}
	}
}
