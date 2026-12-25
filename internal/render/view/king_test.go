package view

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"testing"
	"time"
)

func TestKingLock(t *testing.T) {
	i := NewInterpolator()
	now := time.Now()
	i.Add(protocol.Snapshot{RunID: 1, Tick: 10, Enemies: []protocol.EnemyState{{ID: 1, Kind: protocol.Morgrave}}}, now)
	f := protocol.Vec2{X: 1}
	e := protocol.EnemyState{ID: 1, Kind: protocol.Morgrave, Position: f, Aim: f.Mul(2)}
	i.Add(protocol.Snapshot{RunID: 1, Tick: 12, King: &protocol.KingState{ID: 1, Direction: f, Action: protocol.Sweep}, Enemies: []protocol.EnemyState{e}}, now)
	s := i.Sample(0, now)
	if s.King.Direction != f || s.Enemies[0].Aim != e.Aim || s.Enemies[0].Position != f {
		t.Fatal("lock drift")
	}
	i.Add(protocol.Snapshot{RunID: 2, Tick: 1}, now)
	if i.Sample(0, now).King != nil {
		t.Fatal("stale encounter")
	}
}

func TestKingBufferedSwipeAndDashSeam(t *testing.T) {
	f := protocol.Vec2{X: 1}
	now := time.Now()
	makeSnap := func(tick uint64, at float32, pass uint32, dir protocol.Vec2, start uint64, origin float32) protocol.Snapshot {
		pos := protocol.Vec2{X: at}
		return protocol.Snapshot{RunID: 1, Tick: tick, King: &protocol.KingState{ID: 99, Phase: 2, Action: protocol.Pounce, Pass: pass, Start: start, End: start + 12, RunOrigin: protocol.Vec2{X: origin}, RunLength: 12, Direction: dir},
			Enemies: []protocol.EnemyState{{ID: 99, Kind: protocol.Morgrave, Position: pos, Aim: pos.Add(dir), Velocity: dir.Mul(30)}}}
	}
	i := NewInterpolator()
	a := makeSnap(10, 9, 1, f, 1, 0)
	b := makeSnap(12, 9, 2, f.Mul(-1), 11, 10)
	i.Add(a, now)
	i.Add(b, now)
	for j := 0; j <= 8; j++ {
		alpha := float64(j) / 8
		s := i.Sample(0, now.Add(time.Duration(alpha*float64(i.interval))))
		x := float32(9 + 2*alpha)
		sign := float32(1)
		pass := uint32(1)
		if alpha >= .5 {
			x = float32(11 - 2*alpha)
			sign = -1
			pass = 2
		}
		pos := s.Enemies[0].Position
		if pos.Distance(protocol.Vec2{X: x}) > .0001 || s.King.Pass != pass || s.King.Direction.X != sign || s.Enemies[0].Aim.Sub(pos) != s.King.Direction {
			t.Fatal("buffered reversal cut the endpoint", alpha, pos, s.King)
		}
	}
	if a.King.Pass != 1 || b.King.Length != 0 || b.Enemies[0].Position.X != 9 {
		t.Fatal("changed authoritative source")
	}
	b = makeSnap(14, 7, 2, f.Mul(-1), 11, 10)
	i.Add(b, now)
	prev := float32(10)
	for j := 0; j <= 8; j++ {
		s := i.Sample(0, now.Add(time.Duration(float64(i.interval)*float64(j)/8)))
		if x := s.Enemies[0].Position.X; x >= prev {
			t.Fatal("Morgrave frozen on 15 Hz root at render frame", j, x, prev)
		} else {
			prev = x
		}
	}
}
func TestKingBufferedActionAtTrueContact(t *testing.T) {
	f := protocol.Vec2{Y: 1}
	now := time.Now()
	i := NewInterpolator()
	add := func(tick, start uint64, action protocol.KingAction) {
		i.Add(protocol.Snapshot{Tick: tick, RunID: 1, King: &protocol.KingState{ID: 1, Phase: 1, Direction: f, Action: action, Start: start, End: start + 14}, Enemies: []protocol.EnemyState{{ID: 1, Kind: protocol.Morgrave}}}, now)
	}
	add(22, 9, protocol.Sweep)
	add(24, 23, protocol.Recover)
	for _, c := range []struct {
		u    float64
		want protocol.KingAction
	}{{.1, protocol.Sweep}, {.49, protocol.Sweep}, {.51, protocol.Recover}, {1, protocol.Recover}} {
		s := i.Sample(0, now.Add(time.Duration(float64(i.interval)*c.u)))
		if s.King.Action != c.want {
			t.Fatal("unbuffered boss state", c.u, s.SwarmTick, s.King.Action)
		}
	}
}

func TestKingDamagePresentationMatchesBladeClock(t *testing.T) {
	now := time.Now()
	i := NewInterpolator()
	before := protocol.PlayerState{ID: 1, Resources: protocol.Resources{HP: 45, MaxHP: 100}, TemporaryHP: 3}
	after := before
	after.Resources.HP = 0
	after.TemporaryHP = 0
	after.Dead = true
	i.Add(protocol.Snapshot{Tick: 10, RunID: 1, Players: []protocol.PlayerState{before}}, now)
	hits := []protocol.HitEffect{
		{ID: 1, TargetID: 1, Tick: 11, Damage: 20, Absorbed: 3, Boss: true, BossLead: .5},
		{ID: 2, TargetID: 2, Tick: 12, Damage: 10},
		{ID: 3, TargetID: 1, Tick: 12, Damage: 25, Boss: true},
	}
	i.Add(protocol.Snapshot{Tick: 12, RunID: 1, Defeat: true, Players: []protocol.PlayerState{after}, Hits: hits}, now)
	for _, c := range []struct {
		u          float64
		hp, shield float32
		dead       bool
		hits       int
	}{
		{.0, 45, 3, false, 1}, {.2, 45, 3, false, 1}, {.3, 25, 0, false, 2}, {.75, 25, 0, false, 2}, {1, 0, 0, true, 3},
	} {
		s := i.Sample(1, now.Add(time.Duration(float64(i.interval)*c.u)))
		p := s.Players[0]
		if p.Resources.HP != c.hp || p.TemporaryHP != c.shield || p.Dead != c.dead || s.Defeat != c.dead || len(s.Hits) != c.hits {
			t.Fatal("out of sync boss damage", c, p, s.Hits)
		}
		if c.u < 1 {
			found := false
			for _, h := range s.Hits {
				if h.ID == 2 {
					found = true
				}
			}
			if !found {
				t.Fatal("nonboss hit delayed")
			}
		}
	}
	if got := i.Latest(); !got.Defeat || got.Players[0].Resources.HP != 0 || len(got.Hits) != 3 {
		t.Fatal("presentation modified source of truth")
	}
}

func TestKingWindupPositionLocksAtExactLaunch(t *testing.T) {
	now := time.Now()
	i := NewInterpolator()
	add := func(tick uint64, at float32) {
		i.Add(protocol.Snapshot{Tick: tick, RunID: 1, King: &protocol.KingState{ID: 99, Phase: 1, Action: protocol.Sweep, Start: 30, End: 40, Direction: protocol.Vec2{X: 1}}, Enemies: []protocol.EnemyState{{ID: 99, Kind: protocol.Morgrave, Position: protocol.Vec2{X: at}}}}, now)
	}
	add(35, 0)
	add(37, 1)
	for _, c := range []struct {
		u    float64
		want float32
	}{{.25, .5}, {.5, 1}, {.75, 1}, {1, 1}} {
		s := i.Sample(0, now.Add(time.Duration(float64(i.interval)*c.u)))
		if x := s.Enemies[0].Position.X; x < c.want-.00001 || x > c.want+.00001 {
			t.Fatal("blade moved after windup lock", c, x)
		}
	}
}

func TestKingBeastStopsAndRestartsAtExactSeam(t *testing.T) {
	now := time.Now()
	i := NewInterpolator()
	id := protocol.EntityID(99)
	dir := protocol.Vec2{X: 1}
	before := protocol.Snapshot{Tick: 20, RunID: 1, King: &protocol.KingState{ID: id, Phase: 2, Action: protocol.Pounce, Pass: config.KingPounceCount, Start: 11, End: 21, Direction: dir, RunLength: 10, RunOrigin: protocol.Vec2{}}, Enemies: []protocol.EnemyState{{ID: id, Kind: protocol.Morgrave, Position: protocol.Vec2{X: 10 * config.KingBrakeDistance(.9)}, Velocity: dir.Mul(30 * config.KingBrakeSpeed(.9))}}}
	stop := before
	stop.Tick = 22
	stop.King = &protocol.KingState{ID: id, Phase: 2, Action: protocol.Exposed, LastAction: protocol.Pounce, Pass: config.KingPounceCount, Start: 21, End: 60, Contact: 21, Direction: dir, RunLength: 10}
	stop.Enemies = []protocol.EnemyState{{ID: id, Kind: protocol.Morgrave, Position: protocol.Vec2{X: 10}}}
	i.Add(before, now)
	i.Add(stop, now)
	for _, c := range []struct {
		u    float64
		want float32
		act  protocol.KingAction
		vel  float32
	}{{.25, 10 * config.KingBrakeDistance(.95), protocol.Pounce, 30 * config.KingBrakeSpeed(.95)}, {.50, 10, protocol.Exposed, 0}, {.75, 10, protocol.Exposed, 0}, {1, 10, protocol.Exposed, 0}} {
		s := i.Sample(0, now.Add(time.Duration(float64(i.interval)*c.u)))
		e := s.Enemies[0]
		if s.King.Action != c.act || e.Position.Distance(protocol.Vec2{X: c.want}) > .0001 || e.Velocity.Distance(dir.Mul(c.vel)) > .0001 {
			t.Fatalf("missed exhaustion seam %+v %+v", c, s)
		}
	}
	stop.Tick = 59
	i.Add(stop, now)
	restart := stop
	restart.Tick = 61
	restart.King = &protocol.KingState{ID: id, Phase: 2, Action: protocol.Pounce, LastAction: protocol.Exposed, Start: 60, End: 69, Contact: 60, Direction: dir.Mul(-1), Pass: config.KingPounceCount + 1, RunOrigin: protocol.Vec2{X: 10}, RunLength: 9}
	restart.Enemies = []protocol.EnemyState{{ID: id, Kind: protocol.Morgrave, Position: protocol.Vec2{X: 9}, Velocity: dir.Mul(-30)}}
	i.Add(restart, now)
	for _, c := range []struct {
		u    float64
		want float32
		act  protocol.KingAction
	}{{.25, 10, protocol.Exposed}, {.5, 10, protocol.Pounce}, {.75, 9.5, protocol.Pounce}, {1, 9, protocol.Pounce}} {
		s := i.Sample(0, now.Add(time.Duration(float64(i.interval)*c.u)))
		if s.King.Action != c.act || s.Enemies[0].Position.Distance(protocol.Vec2{X: c.want}) > .0001 {
			t.Fatalf("missed restart seam %+v %+v", c, s)
		}
	}
}

func TestKingAnalyticBrakeBetweenPackets(t *testing.T) {
	k := protocol.KingState{ID: 99, Phase: 2, Action: protocol.Pounce, Pass: config.KingPounceCount, Start: 100, End: 120, RunOrigin: protocol.Vec2{X: 4}, RunLength: 12, Direction: protocol.Vec2{X: 1}}
	makeSnap := func(tick uint64) protocol.Snapshot {
		u := float32(tick-k.Start) / 20
		pos := k.RunOrigin.Add(k.Direction.Mul(k.RunLength * config.KingBrakeDistance(u)))
		vel := k.Direction.Mul(k.RunLength * 30 / 20 * config.KingBrakeSpeed(u))
		return protocol.Snapshot{RunID: 1, Tick: tick, King: &k, Enemies: []protocol.EnemyState{{ID: k.ID, Kind: protocol.Morgrave, Position: pos, Velocity: vel}}}
	}
	for _, fps := range []int{30, 60, 120, 144} {
		i := NewInterpolator()
		now := time.Now()
		prev := float32(1000)
		i.Add(makeSnap(100), now)
		for tick := uint64(102); tick <= 120; tick += 2 {
			i.Add(makeSnap(tick), now)
			for offset := float64(0); offset < 2; offset += 30 / float64(fps) {
				s := i.Sample(0, now.Add(time.Duration(offset/2*float64(i.interval))))
				u := float32((s.SwarmTick - 100) / 20)
				wantX := k.RunOrigin.X + k.RunLength*config.KingBrakeDistance(u)
				wantV := k.RunLength * 30 / 20 * config.KingBrakeSpeed(u)
				e := s.Enemies[0]
				if d := e.Position.Distance(protocol.Vec2{X: wantX}); d > .00005 || e.Velocity.Distance(protocol.Vec2{X: wantV}) > .00005 || e.Velocity.Length() > prev+.00005 {
					t.Fatal("client braking curve/derivative", fps, tick, offset, e, wantX, wantV, prev)
				}
				prev = e.Velocity.Length()
			}
		}
		s := i.Sample(0, now.Add(i.interval))
		if s.Enemies[0].Position.X != 16 || s.Enemies[0].Velocity.Length() != 0 {
			t.Fatal("bad brake endpoint", s)
		}
	}
}
func TestKingAnalyticLeapLoadAndLandingSeams(t *testing.T) {
	k := protocol.KingState{ID: 99, Phase: 2, Action: protocol.KingLeap, Start: 100, End: 100 + config.KingLeapWindup + config.KingLeapAir, Pass: config.KingPounceCount + 2, RunOrigin: protocol.Vec2{X: 2}, RunLength: 7, Direction: protocol.Vec2{Y: 1}}
	snap := func(tick uint64) protocol.Snapshot {
		u := max(float32(0), min(float32(1), (float32(tick-k.Start)-config.KingLeapWindup)/config.KingLeapAir))
		pos := k.RunOrigin.Add(k.Direction.Mul(k.RunLength * u))
		return protocol.Snapshot{RunID: 1, Tick: tick, King: &k, Enemies: []protocol.EnemyState{{ID: k.ID, Kind: protocol.Morgrave, Position: pos}}}
	}
	now := time.Now()
	i := NewInterpolator()
	i.Add(snap(100+config.KingLeapWindup-1), now)
	i.Add(snap(100+config.KingLeapWindup+1), now)
	for _, alpha := range []float64{0, .25, .5, .75, 1} {
		s := i.Sample(0, now.Add(time.Duration(alpha*float64(i.interval))))
		u := max(float32(0), float32(s.SwarmTick-100-config.KingLeapWindup)/config.KingLeapAir)
		want := k.RunOrigin.Add(k.Direction.Mul(k.RunLength * u))
		if s.Enemies[0].Position.Distance(want) > .00001 {
			t.Fatal("moved before takeoff", alpha, s.Enemies[0])
		}
	}
	i.Add(snap(k.End-1), now)
	landing := snap(k.End)
	landing.Tick++
	state := k
	state.Action = protocol.Recover
	state.LastAction = protocol.KingLeap
	state.Contact = k.End
	state.Start = k.End
	state.End = k.End + config.KingLeapRecovery
	landing.King = &state
	i.Add(landing, now)
	for _, alpha := range []float64{0, .25, .5, .75, 1} {
		s := i.Sample(0, now.Add(time.Duration(alpha*float64(i.interval))))
		u := min(float32(1), float32(s.SwarmTick-100-config.KingLeapWindup)/config.KingLeapAir)
		want := k.RunOrigin.Add(k.Direction.Mul(k.RunLength * u))
		if s.Enemies[0].Position.Distance(want) > .00001 {
			t.Fatal("landing drift", alpha, s.Enemies[0])
		}
		if alpha >= .5 && (s.King.Action != protocol.Recover || s.Enemies[0].Velocity.Length() != 0) {
			t.Fatal("landing moved through recovery")
		}
	}
}

func TestKingBashWindupLocksBeforeFistSnap(t *testing.T) {
	now := time.Now()
	i := NewInterpolator()
	add := func(tick uint64, at float32) {
		i.Add(protocol.Snapshot{Tick: tick, RunID: 1, King: &protocol.KingState{ID: 99, Phase: 1, Action: protocol.KingBash, Start: 30, End: 30 + config.KingBashTicks, Direction: protocol.Vec2{Y: 1}}, Enemies: []protocol.EnemyState{{ID: 99, Kind: protocol.Morgrave, Position: protocol.Vec2{Y: at}}}}, now)
	}
	lock := uint64(30 + config.KingBashStepTicks)
	add(lock-1, 0)
	add(lock+1, .09)
	for _, c := range []struct {
		u    float64
		want float32
	}{{.25, .045}, {.5, .09}, {.75, .09}, {1, .09}} {
		s := i.Sample(0, now.Add(time.Duration(float64(i.interval)*c.u)))
		if d := s.Enemies[0].Position.Distance(protocol.Vec2{Y: c.want}); d > .00001 {
			t.Fatal("body drifted after bash lock", c, s.Enemies[0])
		}
	}
}
func TestKingShoveFeedbackNeverPrecedesContact(t *testing.T) {
	now := time.Now()
	i := NewInterpolator()
	before := protocol.PlayerState{ID: 1, Resources: protocol.Resources{HP: 100, MaxHP: 100}}
	after := before
	after.Position.X = 1.75
	after.Resources.HP = 86
	hit := protocol.HitEffect{ID: 1, TargetID: 1, Tick: 101, Boss: true, BossPush: protocol.Vec2{X: .55}, Position: protocol.Vec2{X: 1}, Damage: 14}
	i.Add(protocol.Snapshot{Tick: 100, RunID: 1, Players: []protocol.PlayerState{before}}, now)
	i.Add(protocol.Snapshot{Tick: 102, RunID: 1, Players: []protocol.PlayerState{after}, Hits: []protocol.HitEffect{hit}}, now)
	for _, c := range []struct {
		alpha    float64
		want, hp float32
		hits     int
	}{{0, 0, 100, 0}, {.25, .5, 100, 0}, {.5, 1, 86, 1}, {.75, 1.375, 86, 1}, {1, 1.75, 86, 1}} {
		s := i.Sample(0, now.Add(time.Duration(float64(i.interval)*c.alpha)))
		p := s.Players[0]
		if p.Position.Distance(protocol.Vec2{X: c.want}) > .0001 || p.Resources.HP != c.hp || len(s.Hits) != c.hits {
			t.Fatal("knockback started before contact or missed endpoint", c, p, s.Hits)
		}
	}
	// Also prove continuity when the first contact itself is the newest
	// packet tick and the next packet begins inside the short recoil.
	i = NewInterpolator()
	i.Add(protocol.Snapshot{Tick: 100, RunID: 1, Players: []protocol.PlayerState{before}}, now)
	contact := after
	contact.Position.X = 1.55
	hit.Tick = 102
	i.Add(protocol.Snapshot{Tick: 102, RunID: 1, Players: []protocol.PlayerState{contact}, Hits: []protocol.HitEffect{hit}}, now)
	if got := i.Sample(0, now.Add(i.interval)).Players[0].Position.X; got < .99999 || got > 1.00001 {
		t.Fatal("early snap at packet endpoint", got)
	}
	i.Add(protocol.Snapshot{Tick: 104, RunID: 1, Players: []protocol.PlayerState{after}, Hits: []protocol.HitEffect{hit}}, now)
	if got := i.Sample(0, now).Players[0].Position.X; got < .99999 || got > 1.00001 {
		t.Fatal("snap at next packet start", got)
	}
	if got := i.Sample(0, now.Add(i.interval)).Players[0].Position.X; got != after.Position.X {
		t.Fatal("latest position modified", got)
	}
}

// A delayed packet can span several ticks after the shove. The one-tick
// impact ease must end without reverting to whole-packet interpolation.
func TestKingShoveRemainsAlignedAcrossSkippedSnapshots(t *testing.T) {
	now := time.Now()
	i := NewInterpolator()
	before := protocol.PlayerState{ID: 1, Resources: protocol.Resources{HP: 100, MaxHP: 100}}
	after := before
	after.Position = protocol.Vec2{X: 1.55, Y: 1.6}
	after.Resources.HP = 86
	hit := protocol.HitEffect{ID: 1, TargetID: 1, Tick: 102, Boss: true, BossPush: protocol.Vec2{X: .55}, Position: protocol.Vec2{X: 1}, Damage: 14}
	i.Add(protocol.Snapshot{Tick: 100, RunID: 1, Players: []protocol.PlayerState{before}}, now)
	i.Add(protocol.Snapshot{Tick: 108, RunID: 1, Players: []protocol.PlayerState{after}, Hits: []protocol.HitEffect{hit}}, now)
	for _, alpha := range []float64{0, .125, .25, .3125, .375, .5, .75, 1} {
		s := i.Sample(0, now.Add(time.Duration(float64(i.interval)*alpha)))
		age := s.SwarmTick - 102
		var want protocol.Vec2
		if age < 0 {
			want.X = float32((age + 2) / 2)
		} else {
			w := float32(min(1, age))
			w = w * w * (3 - 2*w)
			want = protocol.Vec2{X: 1 + .55*w, Y: float32(age/6) * 1.6}
		}
		if d := s.Players[0].Position.Distance(want); d > .0001 {
			t.Fatalf("skipped-packet shove jumped during interpolation at %.3f: %+v want %+v", alpha, s.Players[0].Position, want)
		}
	}
}

func TestKingStunPresentationMatchesBufferedScreamWithoutChangingControls(t *testing.T) {
	now := time.Now()
	i := NewInterpolator()
	id := protocol.EntityID(99)
	k := &protocol.KingState{ID: id, Phase: 2, Action: protocol.Recover, LastAction: protocol.Roar, Start: 101, End: 101 + config.KingRoarRecover, Contact: 101}
	healthy := protocol.PlayerState{ID: 1, Resources: protocol.Resources{HP: 100, MaxHP: 100}}
	stunned := healthy
	stunned.Conditions = &protocol.Conditions{}
	end := uint64(101 + config.KingStun)
	stunned.Conditions[protocol.Stun] = protocol.ConditionTimer{Source: id, Start: 101, End: end}
	stunned.StunnedUntil = float32(end) / protocol.TickRate
	i.Add(protocol.Snapshot{Tick: 100, RunID: 1, King: k, Players: []protocol.PlayerState{healthy}}, now)
	i.Add(protocol.Snapshot{Tick: 102, RunID: 1, King: k, Players: []protocol.PlayerState{stunned}}, now)
	remaining := func(s protocol.Snapshot) float32 {
		return max(float32(0), s.Players[0].StunnedUntil-float32(s.Tick)/protocol.TickRate-s.FrameOffset)
	}
	for _, alpha := range []float64{.1, .4, .5, .75, 1} {
		raw := i.Sample(1, now.Add(time.Duration(float64(i.interval)*alpha)))
		visual := i.KingStunPresentation(raw)
		want := float32(0)
		if raw.SwarmTick >= 101 {
			want = float32(float64(end)-raw.SwarmTick) / protocol.TickRate
		}
		if delta := remaining(visual) - want; delta > 1e-5 || delta < -1e-5 {
			t.Fatal("stun display not synced to scream", alpha, remaining(visual), want)
		}
		if raw.Players[0].StunnedUntil != stunned.StunnedUntil || !raw.Players[0].Conditions.Active(protocol.Stun, raw.Tick) {
			t.Fatal("visual sampling altered authoritative local control")
		}
	}
	i.Add(protocol.Snapshot{Tick: end - 1, RunID: 1, King: k, Players: []protocol.PlayerState{stunned}}, now)
	i.Add(protocol.Snapshot{Tick: end + 1, RunID: 1, King: k, Players: []protocol.PlayerState{healthy}}, now)
	for _, alpha := range []float64{0, .25, .5, .75, 1} {
		raw := i.Sample(1, now.Add(time.Duration(float64(i.interval)*alpha)))
		visual := i.KingStunPresentation(raw)
		want := float32(max(float64(0), float64(end)-raw.SwarmTick)) / protocol.TickRate
		if delta := remaining(visual) - want; delta > 1e-5 || delta < -1e-5 {
			t.Fatal("stun disappeared before scream end", alpha, remaining(visual), want)
		}
		if raw.Players[0].StunnedUntil != 0 || raw.Players[0].Conditions.Active(protocol.Stun, raw.Tick) {
			t.Fatal("visual expiry extended actual stun")
		}
	}
	other := stunned
	other.Conditions = &protocol.Conditions{}
	other.Conditions[protocol.Stun] = protocol.ConditionTimer{Source: 77, Start: 101, End: end}
	unchanged := protocol.Snapshot{Tick: 102, SwarmTick: 100.5, King: k, Players: []protocol.PlayerState{other}}
	if got := i.KingStunPresentation(unchanged).Players[0]; got.StunnedUntil != other.StunnedUntil {
		t.Fatal("other stun source changed")
	}
}
