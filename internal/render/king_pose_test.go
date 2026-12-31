package render

import (
	"dungeonforge/internal/config"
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

func TestKingContactPose(t *testing.T) {
	for _, a := range []protocol.KingAction{protocol.Sweep, protocol.KingHew, protocol.Roar} {
		k := &protocol.KingState{Action: a, Phase: 1, Start: 40, End: 70}
		if a == protocol.Roar {
			k.Phase = 2
		}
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
		if a == protocol.KingHew && math.Abs(float64(after.along(kingBlade).Y)) > .09 {
			t.Fatal("tip misses floor", after)
		}
		if a == protocol.Roar && (after.spread != 1 || after.lean >= 0 || after.along(kingBlade).Y > 0 || after.axis.Y > -.99) {
			t.Fatal("sword must stay planted and hands fully free", after)
		}
		for frame := 0; frame < 60; frame++ {
			s.Tick = 70 + uint64(frame/2)
			s.FrameOffset = float32(frame%2) / 60
			pose := kingPose(s)
			if rl.Vector3LengthSqr(pose.axis) < .99 {
				t.Fatal("degenerate sword axis", a, frame)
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
				if kingPose(fresh) != pose {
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
			exportSculptures(t, filepath.Join(dir, name), parts[:], []string{"cuirass", "helm", "skull", "diadem", "soul-flame", "pauldron", "limb", "gauntlet", "boot", "mantle", "sword", "runes", "cracks", "reliquary", "soul"})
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
	for _, fps := range []int{30, 60, 120, 144} {
		last := -math.Pi
		for i := 0; i <= (config.KingSweepTicks*fps+29)/30; i++ {
			s := protocol.Snapshot{King: k, Tick: 30 + uint64(i*30/fps), FrameOffset: float32(i*30%fps) / float32(fps*30)}
			p := kingPose(s)
			// The swing now starts behind the shoulder. X reverses at
			// ninety degrees, while the actual heading keeps increasing.
			heading := math.Atan2(float64(p.axis.X), float64(p.axis.Z))
			if s.Tick >= k.Start+config.KingSweepLoadTicks && heading < last-.0001 {
				t.Fatal("reversed sweep", fps, i)
			}
			last = heading
		}
		if last < -.001 || last > .001 {
			t.Fatal("missed contact", fps, last)
		}
	}
}

func TestKingCarryAndFollowThrough(t *testing.T) {
	k := &protocol.KingState{Action: protocol.Approach, Start: 60, End: 105, Phase: 1}
	for i := 0; i <= 90; i++ {
		p := kingPose(protocol.Snapshot{King: k, Tick: 60 + uint64(i/2), FrameOffset: float32(i%2) / 60})
		if tip := p.along(kingBlade); math.Abs(float64(tip.Y)) > .00001 || tip.Z > -2 || tip.X > -1 || p.grip.X >= 0 || p.grip.Y > 1.8 || p.free != 1 || p.socket != 0 {
			t.Fatal("lost one-handed floor contact", i, p)
		}
	}
	k.Action, k.Start, k.End = protocol.Sweep, 105, 105+config.KingSweepTicks
	pose := func(tick uint64) royalPose { return kingPose(protocol.Snapshot{King: k, Tick: tick}) }
	wind, hit := pose(k.Start+config.KingSweepLoadTicks), pose(k.End)
	k.Action, k.LastAction, k.Contact, k.Start, k.End = protocol.Recover, protocol.Sweep, k.End, k.End, k.End+config.KingRecovery
	follow := pose(k.Start + config.KingSweepFollowTicks)
	// Test the world-space blade tip, not unscaled model metres. The
	// target's body radius bridges the remaining centre-to-surface gap.
	tipReach := hit.along(kingBlade).Z * morgraveScale
	if wind.axis.Z >= 0 || follow.axis.Z >= 0 || wind.twist >= -.47 || follow.twist <= .47 || tipReach > config.KingSweepRadius || tipReach < config.KingSweepRadius-.25 {
		t.Fatal(wind, hit, follow, tipReach)
	}
}
func TestKingTripodAndTransformation(t *testing.T) {
	standing := kingCarry(0, 0)
	running := kingCarry(1, 0)
	if running.lean < .8 || running.along(.68).Y < 1.8 || running.socket != 1 || running.free != 1 || standing.drag != 1 {
		t.Fatal("stances indistinguishable", standing, running)
	}
	for _, phase := range []float32{0, .10, .36, .53} {
		h := kingSupport(phase*2*math.Pi, 1)
		if h.Y != .17 || h.X <= 0 || h.Z < .45 {
			t.Fatal("lifted support knuckles", h)
		}
	}
	if kingSupport(.75*2*math.Pi, 1).Y <= .50 {
		t.Fatal("missing hand return stroke")
	}
	k := &protocol.KingState{Action: protocol.Roar, Start: 100, End: 148, Phase: 2}
	at := func(tick uint64) royalPose { return kingPose(protocol.Snapshot{King: k, Tick: tick}) }
	armed, set, shout := at(100), at(122), at(147)
	if armed.beast != 0 || set.spread != 0 || set.along(kingBlade).Y > 0 || shout.spread < .99 || shout.grip != set.grip {
		t.Fatal(armed, set, shout)
	}
	k.Action, k.LastAction, k.Start, k.Contact, k.End = protocol.Recover, protocol.Roar, 148, 148, 148+config.KingRoarRecover
	if p := at(148 + config.KingRoarRecover); p.beast != 1 || p.free != 1 || p.spread != 0 || p.axis.Z > -.75 {
		t.Fatal("missing pickup and low carry", p)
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

func poseTime44(k *protocol.KingState, tick float64) royalPose {
	whole, frac := math.Modf(tick)
	return kingPose(protocol.Snapshot{Tick: uint64(whole), FrameOffset: float32(frac) / protocol.TickRate, King: k})
}
func TestKingEdgeLeadsBothCutsAndHew(t *testing.T) {
	for _, act := range []protocol.KingAction{protocol.Sweep, protocol.KingHew} {
		for _, side := range []int8{-1, 1} {
			n := uint64(config.KingSweepTicks)
			if act == protocol.KingHew {
				n = config.KingHewTicks
			}
			k := protocol.KingState{Start: 30, End: 30 + n, Phase: 1, Action: act, SwingSide: side}
			for tick := float64(k.End) - 3; tick < float64(k.End); tick += .125 {
				p := poseTime44(&k, tick)
				before, after := poseTime44(&k, tick-.001), poseTime44(&k, tick+.001)
				travel := rl.Vector3Subtract(after.along(kingBlade), before.along(kingBlade))
				// Translating the blade along its length doesn't strike the
				// flat. Measure only motion perpendicular to the blade axis.
				travel = rl.Vector3Normalize(rl.Vector3Subtract(travel, rl.Vector3Scale(p.axis, rl.Vector3DotProduct(travel, p.axis))))
				edge := math.Abs(float64(rl.Vector3DotProduct(travel, p.edge)))
				face := math.Abs(float64(rl.Vector3DotProduct(travel, rl.Vector3CrossProduct(p.edge, p.axis))))
				if edge < .97 || face > .1 {
					t.Fatalf("%s side %d tick %.2f leading edge %.3f; broad face %.3f", act, side, tick, edge, face)
				}
			}
		}
	}
}
func TestKingSwordNeverSnapsAcrossStances(t *testing.T) {
	chain := []protocol.KingState{{Phase: 1, Action: protocol.Approach, Start: 1, End: 80}}
	tick := uint64(80)
	contact := uint64(0)
	last := protocol.KingAction("")
	push := func(act protocol.KingAction, side int8, duration uint64) {
		chain = append(chain, protocol.KingState{Phase: 1, Action: act, SwingSide: side, LastAction: last, Contact: contact, Start: tick, End: tick + duration})
		tick += duration
	}
	for _, side := range []int8{1, -1} {
		push(protocol.Sweep, side, config.KingSweepTicks)
		last, contact = protocol.Sweep, tick
		duration := uint64(config.KingRecovery)
		if side < 0 {
			duration = config.KingComboRecovery
		}
		push(protocol.Recover, side, duration)
		push(protocol.Approach, side, config.KingComboGap)
	}
	push(protocol.KingHew, -1, config.KingHewTicks)
	last, contact = protocol.KingHew, tick
	push(protocol.Recover, -1, config.KingHewRecovery)

	check := func(a, b royalPose, tag string, eps float32) {
		t.Helper()
		for _, pair := range [][2]point3{{a.grip, b.grip}, {a.along(kingBlade), b.along(kingBlade)}, {a.edge, b.edge}} {
			if d := rl.Vector3Distance(pair[0], pair[1]); d > eps {
				t.Fatalf("%s noncontinuous weapon %.4f", tag, d)
			}
		}
	}
	for i, k := range chain {
		if i > 0 {
			check(poseTime44(&chain[i-1], float64(k.Start)), poseTime44(&k, float64(k.Start)), string(k.Action), .0001)
		}
		for j := k.Start; j < k.End; j++ {
			src := protocol.KingInterrupted{Action: k.Action, LastAction: k.LastAction, Start: k.Start, End: k.End, Contact: k.Contact, SwingSide: k.SwingSide}
			cry := protocol.KingState{Phase: 2, Action: protocol.Roar, Start: j, End: j + config.KingRoarTicks, Interrupted: &src}
			check(poseTime44(&k, float64(j)), poseTime44(&cry, float64(j)), "interrupted "+string(k.Action), .0001)
			// Detect pole flips/long quaternion paths that miss a pose even
			// when the two action endpoints themselves happen to agree.
			for n := 0; n < 16; n++ {
				tick := float64(j) + float64(n)/16
				check(poseTime44(&k, tick), poseTime44(&k, tick+.0001), string(k.Action), .001)
			}
		}
	}
}
func TestKingSprintPlantedHandAndReversalPose(t *testing.T) {
	a := protocol.KingState{Phase: 2, Start: 40, End: 67, Action: protocol.Pounce, Pass: 1}
	b := a
	b.Start, b.End, b.Pass = 67, 94, 2
	p, q := poseTime44(&a, 67), poseTime44(&b, 67)
	if p != q || p.beast != 1 || p.socket != 1 || p.free != 1 {
		t.Fatalf("leg reversal reset the hunter: %+v %+v", p, q)
	}
	z0, y0 := kingSprintLimb(0)
	z1, y1 := kingSprintLimb(.13 * 2 * math.Pi)
	if math.Abs(float64((z1-z0)*morgraveScale+.13*kingSprintCycle)) > .0001 || y0 != 0 || y1 != 0 {
		t.Fatal("support hand slides in world space", z0, z1, y0, y1)
	}
}

// Look for a visually impossible shortest rotation during pickup/recovery:
// a mathematically smooth weapon can still tunnel through the floor/helm.
func TestKingBladeClearance(t *testing.T) {
	check := func(name string, k protocol.KingState) {
		low, near := float32(10), float32(10)
		var loAt, nearAt float64
		for j := float64(k.Start); j <= float64(k.End); j += .0625 {
			p := poseTime44(&k, j)
			pelvis := v3(0, 1.73-.78*p.beast-1.11*p.knee-.18*p.stride, .13*p.beast+.16*p.stride)
			torso := rl.MatrixMultiply(rl.MatrixRotateX(-p.lean), modelTransform(pelvis, v3(1, 1, 1), p.twist))
			head := rl.Vector3Transform(v3(0, 1.54, .06), torso)
			if p.socket > 0 {
				anchor := rl.Vector3Add(rl.Vector3Transform(v3(-.45, 1.06, 0), torso), v3(-.045, .262, .015))
				p.grip = rl.Vector3Add(p.grip, rl.Vector3Scale(rl.Vector3Subtract(anchor, kingCarry(p.beast, 0).along(.68)), p.socket))
			}
			if y := p.along(kingBlade).Y; y < low {
				low, loAt = y, j
			}
			d := rl.Vector3Subtract(head, p.grip)
			mid := min(float32(kingBlade), max(float32(.37), rl.Vector3DotProduct(d, p.axis)))
			if dist := rl.Vector3Distance(head, p.along(mid)); dist < near {
				near, nearAt = dist, j
			}
		}
		if low < -.125 || near < .26 {
			t.Errorf("%s lowest tip %.3f @%.2f; nearest helm %.3f @%.2f", name, low, loAt, near, nearAt)
		}
	}
	for _, side := range []int8{1, -1} {
		check("lift", protocol.KingState{Start: 30, End: 30 + config.KingSweepTicks, Action: protocol.Sweep, Phase: 1, SwingSide: side})
		for _, duration := range []uint64{config.KingRecovery, config.KingComboRecovery} {
			contact := uint64(30 + config.KingSweepTicks)
			check("sweep follow and settle", protocol.KingState{Start: contact, End: contact + duration, Contact: contact, Action: protocol.Recover, LastAction: protocol.Sweep, Phase: 1, SwingSide: side})
		}
		check("lower blade", protocol.KingState{Start: 30 + config.KingSweepTicks + config.KingRecovery, End: 86, Action: protocol.Approach, Phase: 1, LastAction: protocol.Sweep, Contact: 30 + config.KingSweepTicks, SwingSide: side})
	}
	check("boss bash", protocol.KingState{Start: 30, End: 30 + config.KingBashTicks, Phase: 1, Action: protocol.KingBash})
	check("bash settle", protocol.KingState{Start: 30 + config.KingBashTicks, End: 30 + config.KingBashTicks + config.KingBashRecovery, Contact: 30 + config.KingBashTicks, Phase: 1, Action: protocol.Recover, LastAction: protocol.KingBash})
	check("bash from sweep guard", protocol.KingState{Start: 30, End: 30 + config.KingBashTicks, Contact: 19, Phase: 1, Action: protocol.KingBash, LastAction: protocol.Sweep, SwingSide: 1})
	check("hew", protocol.KingState{Start: 30, End: 30 + config.KingHewTicks, Action: protocol.KingHew, Phase: 1})
	check("hew return", protocol.KingState{Start: 30 + config.KingHewTicks, End: 30 + config.KingHewTicks + config.KingHewRecovery, Action: protocol.Recover, Phase: 1, LastAction: protocol.KingHew, Contact: 30 + config.KingHewTicks})
	for _, action := range []protocol.KingAction{protocol.Sweep, protocol.KingHew, protocol.KingBash, protocol.Recover, protocol.Approach} {
		for _, side := range []int8{-1, 1} {
			last := protocol.Sweep
			if action == protocol.Recover && side == -1 {
				last = protocol.KingHew
			}
			for j := uint64(30); j < 45; j += 2 {
				src := protocol.KingInterrupted{Action: action, LastAction: last, Start: 30, End: 45, Contact: 30, SwingSide: side}
				check("interrupt "+string(action), protocol.KingState{Start: j, End: j + 48, Phase: 2, Action: protocol.Roar, Interrupted: &src})
			}
		}
	}
	check("brake", protocol.KingState{Start: 88, End: 100, Phase: 2, Action: protocol.Pounce, Pass: config.KingPounceCount})
	check("leap", protocol.KingState{Start: 100, End: 100 + config.KingLeapWindup + config.KingLeapAir, Phase: 2, Action: protocol.KingLeap, Pass: config.KingPounceCount + 2})
	check("leap recover", protocol.KingState{Start: 132, End: 132 + config.KingLeapRecovery, Phase: 2, Action: protocol.Recover, LastAction: protocol.KingLeap, Pass: config.KingPounceCount + 2})
	check("exhausted", protocol.KingState{Start: 100, End: 139, Phase: 2, Action: protocol.Exposed, LastAction: protocol.Pounce, Pass: config.KingPounceCount})
	check("plant", protocol.KingState{Start: 75, End: 123, Action: protocol.Roar, Phase: 2})
	check("unplant", protocol.KingState{Start: 123, End: 123 + config.KingRoarRecover, Action: protocol.Recover, Phase: 2, LastAction: protocol.Roar, Contact: 123})
}

// Both authoritative and rendered edge use the same local game-metre
// sockets, from ready position through the positive or negative follow-through.
func TestKingSweepMatchesAuthoritativeEdge(t *testing.T) {
	for _, side := range []int8{-1, 1} {
		strike := protocol.KingState{Action: protocol.Sweep, Phase: 1, SwingSide: side, Start: 100, End: 100 + config.KingSweepTicks}
		recover := strike
		recover.Action, recover.LastAction = protocol.Recover, protocol.Sweep
		recover.Contact, recover.Start, recover.End = strike.End, strike.End, strike.End+config.KingRecovery
		for age := float64(config.KingSweepLoadTicks); age <= config.KingSweepTicks+config.KingSweepFollowTicks; age += .0625 {
			k := &strike
			if age >= config.KingSweepTicks {
				k = &recover
			}
			p := poseTime44(k, 100+age)
			wantRoot, wantTip := config.KingSweepBlade(config.KingSweepAngle(side, float32(age)))
			local := func(d float32) protocol.Vec2 {
				v := rl.Vector3Scale(p.along(d), morgraveScale)
				return protocol.Vec2{X: v.X, Y: v.Z}
			}
			if local(kingBladeRoot).Distance(wantRoot) > .00001 || local(kingBlade).Distance(wantTip) > .00001 {
				t.Fatalf("side=%d age=%v: visible blade does not match server", side, age)
			}
		}
	}
}

func TestKingHitFeedbackUsesBufferedClock(t *testing.T) {
	h := protocol.PlayerState{ID: 1, Resources: protocol.Resources{HP: 50, MaxHP: 100}}
	hit := protocol.HitEffect{ID: 1, TargetID: 1, Tick: 19, Damage: 22, Boss: true, Incoming: protocol.Vec2{Y: 1}}
	s := protocol.Snapshot{Tick: 20, SwarmTick: 18.25, FrameOffset: .03, Hits: []protocol.HitEffect{hit}}
	if combatHitAge(s, hit) >= 0 {
		t.Fatal("future contact aged before rendered blade")
	}
	if _, alpha := incomingCue(s, h); alpha != 0 {
		t.Fatal("premature damage reaction", alpha)
	}
	s.SwarmTick = 18.75
	hit.BossLead = .75
	s.Hits[0] = hit
	if age := combatHitAge(s, hit); math.Abs(float64(age)-.5/30) > .00001 {
		t.Fatal("incorrect age after contact", age)
	}
	if _, alpha := incomingCue(s, h); alpha <= 0 {
		t.Fatal("missing damage reaction")
	}
	hit.Boss = false
	if age := combatHitAge(s, hit); math.Abs(float64(age)-1./30-.03) > .00001 {
		t.Fatal("changed another actor's damage clock", age)
	}
}

func TestKingExhaustionRestsThenReturnsToIdenticalTripod(t *testing.T) {
	standing := kingCarry(1, 0)
	for _, duration := range []uint64{config.KingExposed, config.KingLastExposed} {
		rest := protocol.KingState{Phase: 2, Action: protocol.Exposed, LastAction: protocol.Pounce, Pass: config.KingPounceCount, Start: 100, End: 100 + duration, Contact: 100}
		if poseTime44(&rest, 100) != brakingKing(0) || poseTime44(&rest, float64(rest.End)) != standing {
			t.Fatal("exhaustion changed seam pose")
		}
		mid := poseTime44(&rest, 112)
		if mid.tired < .99 || mid.knee < .26 || mid.lean < 1.10 || mid.beast != 1 || mid.socket != 1 || mid.free != 1 || mid.spread != 0 {
			t.Fatal("pause does not read as exhausted supported knight", mid)
		}
		if rl.Vector3Distance(mid.along(.68), standing.along(.68)) > .0001 {
			t.Fatal("shoulder socket drift in exhausted pose")
		}
		restart := protocol.KingState{Phase: 2, Action: protocol.Pounce, LastAction: protocol.Exposed, Start: rest.End, End: rest.End + 8, Pass: config.KingPounceCount + 1}
		if p := poseTime44(&restart, float64(restart.Start)); p != standing {
			t.Fatal("restart changed socket")
		}
		for age := float32(0); age <= float32(duration); age += .0625 {
			p := poseTime44(&rest, float64(rest.Start)+float64(age))
			after := poseTime44(&rest, float64(rest.Start)+float64(age)+.001)
			if rl.Vector3Distance(p.along(kingBlade), after.along(kingBlade)) > .005 || rl.Vector3LengthSqr(p.axis) < .999 || p.along(kingBlade).Y < 0 {
				t.Fatal("snapped/exited floor during vulnerable pose", age, p, after)
			}
		}
		for step := float32(0); step < 2*math.Pi; step += .125 {
			// Weight-bearing hand and all three supports become fixed,
			// not a hidden running cycle while the boss is vulnerable.
			hand := kingSprintSupport(step, 0)
			if hand != v3(.59, .17, 1.28) {
				t.Fatal("planted hand drift", step, hand)
			}
			for _, side := range []float32{-1, 1} {
				foot := kingSprintFoot(side, step, 1, 0)
				if foot.Y != .011 || foot != kingSprintFoot(side, 0, 1, 0) {
					t.Fatal("planted foot drifts", side, step, foot)
				}
			}
		}

		if kingSprintWeight(&rest, 0) != 0 || kingSprintWeight(&rest, kingSettleTicks) != 0 || kingSprintWeight(&restart, 0) != 0 || kingSprintWeight(&restart, 3) != 1 {
			t.Fatal("gait endpoints don't match at exposed transitions")
		}
		restart.Pass++
		restart.LastAction = ""
		if kingSprintWeight(&restart, 0) != 1 {
			t.Fatal("short dash inside burst resets stride")
		}
	}
}

func TestKingNonlinearBrakingPoseAndGait(t *testing.T) {
	run := protocol.KingState{Start: 100, End: 115, Phase: 2, Action: protocol.Pounce, Pass: config.KingPounceCount}
	rest := protocol.KingState{Start: 115, End: 115 + config.KingExposed, Phase: 2, Action: protocol.Exposed, LastAction: protocol.Pounce, Pass: config.KingPounceCount}
	if poseTime44(&run, 115) != poseTime44(&rest, 115) {
		t.Fatal("brake/exposed pose snaps")
	}
	if kingSprintWeight(&run, 0) != 1 || kingSprintWeight(&run, 15) != 0 || kingSprintWeight(&rest, 0) != 0 {
		t.Fatal("braking did not settle by the stop")
	}
	for _, fps := range []float32{30, 60, 120, 144} {
		prev := float32(1)
		for age := float32(0); age < 15; age += 30 / fps {
			w := kingSprintWeight(&run, age)
			want := config.KingBrakeSpeed(age/15) / config.KingBrakeSpeed(0)
			if math.Abs(float64(w-want)) > .00001 || w > prev+.00001 {
				t.Fatal("nonlinear gait deviated from acceleration", fps, age, w, want, prev)
			}
			prev = w
		}
	}
	// The decline begins gently and becomes steeper rather than
	// blending at a constant rate or suddenly stopping on the seam.
	if 1-kingSprintWeight(&run, 3) >= kingSprintWeight(&run, 12)-kingSprintWeight(&run, 15) {
		t.Fatal("not stronger braking toward finish")
	}
}
func TestKingLeapContactAndContinuousRoot(t *testing.T) {
	leap := protocol.KingState{Phase: 2, Action: protocol.KingLeap, Start: 100, End: 100 + config.KingLeapWindup + config.KingLeapAir, Pass: config.KingPounceCount + 2}
	land := protocol.KingState{Phase: 2, Action: protocol.Recover, LastAction: protocol.KingLeap, Start: leap.End, End: leap.End + config.KingLeapRecovery, Contact: leap.End, Pass: config.KingPounceCount + 2}
	restart := protocol.KingState{Phase: 2, Action: protocol.Pounce, LastAction: protocol.KingLeap, Start: land.End, End: land.End + 9, Pass: config.KingPounceCount + 3}
	carry := kingCarry(1, 0)
	if poseTime44(&leap, 100) != carry || poseTime44(&leap, float64(leap.End)) != poseTime44(&land, float64(land.Start)) || poseTime44(&land, float64(land.End)) != poseTime44(&restart, float64(restart.Start)) {
		t.Fatal("noncontinuous leap transitions")
	}
	loaded := poseTime44(&leap, 100+config.KingLeapWindup)
	if loaded.knee < .29 || loaded.flight != 0 || loaded.free != 1 || loaded.socket != 1 {
		t.Fatal("missing visible leap load", loaded)
	}
	apex := poseTime44(&leap, 100+config.KingLeapWindup+config.KingLeapAir*.5)
	if apex.flight < .98 || apex.claw > .01 || apex.free != 1 || apex.socket != 1 {
		t.Fatal("not a tucked free-handed leap", apex)
	}
	contact := poseTime44(&leap, float64(leap.End))
	if contact.claw != 1 || contact.flight != 0 || contact.knee < .30 || contact.socket != 1 {
		t.Fatal("missing landing claw and crouch", contact)
	}
	for _, fps := range []float64{30, 60, 120, 144} {
		for age := float64(0); age <= config.KingLeapWindup+config.KingLeapAir; age += 30 / fps {
			now := 100 + age
			raw := protocol.Snapshot{King: &leap, Tick: 100, SwarmTick: now}
			got := kingLeapWorldHeight(raw)
			if math.Abs(float64(got)-float64(config.KingLeapHeight(float32(age)))) > .00001 || got < 0 || got > config.KingLeapHeightMax+.00001 {
				t.Fatal("wrong root elevation", fps, age, got)
			}
			p := poseTime44(&leap, now)
			if rl.Vector3Distance(p.along(.68), carry.along(.68)) > .0001 || p.socket != 1 || p.free != 1 {
				t.Fatal("released weapon during flight", fps, age, p)
			}
			next := poseTime44(&leap, now+.001)
			if rl.Vector3Distance(next.along(kingBlade), p.along(kingBlade)) > .003 {
				t.Fatal("blade discontinuity across takeoff or landing", fps, age)
			}
		}
	}
	s := protocol.Snapshot{King: &leap, Tick: leap.Start + config.KingLeapWindup + config.KingLeapAir/2}
	if got := kingLeapWorldHeight(s); math.Abs(float64(got)-config.KingLeapHeightMax) > .00001 {
		t.Fatal("missing leap apex", got)
	}
	s.King = &land
	s.Tick = land.Start
	if kingLeapWorldHeight(s) != 0 {
		t.Fatal("landing damage while still airborne")
	}
}
