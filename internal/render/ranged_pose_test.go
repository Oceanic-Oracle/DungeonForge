package render

import (
	"math"
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestStaffReleaseAtCrystal(t *testing.T) {
	for _, yaw := range []float32{0, math.Pi / 2, -math.Pi / 2, math.Pi, .72} {
		base := v3(2, 0, -3)
		expected := modelPoint(base, yaw, config.StaffSide, config.StaffHeight, config.StaffForward)
		socket := staffCast(v3(.4, .8, .2), .5)
		tip := rl.Vector3Transform(v3(0, crystalHeight, 0), socket)
		actual := rl.Vector3Transform(tip, modelTransform(base, v3(1, 1, 1), yaw))
		if rl.Vector3Distance(actual, expected) > .0001 {
			t.Errorf("yaw %v: crystal %v, bolt %v", yaw, actual, expected)
		}
	}
}

func TestRangerRunningGrip(t *testing.T) {
	rig := cryptRig{ranger: true, grip: 4}
	rig.arms[1] = [3]int{1, 2, 3}
	shoulder := v3(-.2, 1.1, 0)
	grip := rig.runningArm(rig.grip, point3{}, shoulder, 1)
	elbow := rig.runningArm(rig.arms[1][1], point3{}, shoulder, 1)
	idle := rangerBow(grip, elbow, point3{}, point3{}, 0, 0)
	if idle.shoulderDrop < .08 || idle.gripElbow.X < elbow.X+.05 || idle.grip.Y > grip.Y-.15 {
		t.Fatalf("idle arm should hang lower with elbow closer to torso: %+v", idle)
	}
	for _, run := range []float32{0, .5, 1} {
		for frame := 0; frame <= 200; frame++ {
			p := rangerBow(grip, elbow, point3{}, point3{}, float32(frame)/200, run)
			for _, side := range []float32{-1, 1} {
				tip := rl.Vector3Transform(bowLimb(side, 1), p.transform)
				if tip.Y < .1 || (frame == 0 && side*(tip.Z-p.grip.Z) < .25) {
					t.Fatalf("run %v frame %d: unexpected bow tip %v", run, frame, tip)
				}
				// Project points along the bracer onto each half of the string.
				line := rl.Vector3Subtract(tip, p.nock)
				for i := 0; i <= 32; i++ {
					arm := rl.Vector3Lerp(p.grip, p.gripElbow, float32(i)/32)
					u := rl.Vector3DotProduct(rl.Vector3Subtract(arm, p.nock), line) / rl.Vector3LengthSqr(line)
					near := rl.Vector3Lerp(p.nock, tip, min(1, max(0, u)))
					if d := rl.Vector3Distance(arm, near); d < .11 {
						t.Fatalf("run %v frame %d: string only %.3f from forearm", run, frame, d)
					}
				}
			}
		}
	}
}

func TestRangerDrawAndRelease(t *testing.T) {
	pose := func(t float32) bowPose { return rangerBow(v3(-.2, .9, .3), point3{}, point3{}, point3{}, t, 0) }
	drawn := pose(.47)
	if !drawn.loaded || drawn.palm != drawn.nock || drawn.grip.Z-drawn.nock.Z < .58 || drawn.grip.X != drawn.nock.X {
		t.Fatalf("draw: %+v", drawn)
	}
	for _, p := range []bowPose{pose(0), pose(.58), pose(1)} {
		a := rl.Vector3Transform(bowLimb(-1, 1), p.transform)
		b := rl.Vector3Transform(bowLimb(1, 1), p.transform)
		if p.loaded || rl.Vector3Distance(p.nock, rl.Vector3Lerp(a, b, .5)) > .0001 {
			t.Fatalf("slack string: %+v", p)
		}
	}
}

func TestRangerArrowContinuity(t *testing.T) {
	now := time.Now()
	for _, yaw := range []float32{0, math.Pi / 2, -math.Pi / 2, math.Pi, .72} {
		owner := protocol.PlayerState{ID: 1, Class: protocol.Ranger, Position: protocol.Vec2{X: 2, Y: -3}, Aim: view.OrbitOffset(yaw, 0, 1), AttackPending: true}
		next := owner
		next.Position.X += .24
		next.Aim = view.OrbitOffset(yaw+.4, 0, 1)
		start := next.Position.Add(view.OrbitOffset(yaw+.4, config.BowSide, config.BowForward))
		shot := protocol.ProjectileState{ID: 2, Kind: protocol.Arrow, OwnerID: owner.ID, Height: config.BowHeight, SpawnPosition: start, Position: start.Add(next.Aim.Mul(.63)), Velocity: next.Aim.Mul(19)}
		samples := view.NewInterpolator()
		samples.Add(protocol.Snapshot{Tick: 1, Players: []protocol.PlayerState{owner}}, now)
		samples.Add(protocol.Snapshot{Tick: 3, Players: []protocol.PlayerState{next}, Projectiles: []protocol.ProjectileState{shot}}, now)
		first := samples.Sample(owner.ID, now).Projectiles[0]
		dir := first.Velocity.Normalize()
		flight := rangerArrowTransform(worldPosition(first.Position, first.Height), dir, float32(math.Atan2(float64(dir.X), float64(dir.Y))))
		bow := rangerBow(point3{}, point3{}, point3{}, point3{}, .499, 0)
		base := modelTransform(worldPosition(owner.Position, 0), v3(1, 1, 1), yaw)
		for _, end := range []point3{{}, v3(0, 0, view.RangerArrowLength)} {
			before := rl.Vector3Transform(rl.Vector3Add(bow.nock, end), base)
			after := rl.Vector3Transform(end, flight)
			if rl.Vector3Distance(before, after) > .0001 {
				t.Errorf("yaw %v: arrow jumped from %v to %v", yaw, before, after)
			}
		}
		last := samples.Sample(owner.ID, now.Add(time.Second/15)).Projectiles[0]
		if last.Position.Distance(shot.Position) > .0001 || last.Velocity.Distance(shot.Velocity) > .0001 {
			t.Errorf("missed server trajectory: %+v", last)
		}
	}
}

func TestStaffRecovery(t *testing.T) {
	hand := v3(-.4, .8, .42)
	previous := v3(0, 0, 0)
	for frame := 50; frame <= 100; frame++ {
		socket := staffCast(hand, float32(frame)/100)
		grip := rl.Vector3Transform(point3{}, socket)
		crystal := rl.Vector3Transform(v3(0, crystalHeight, 0), socket)
		if crystal.Y <= grip.Y || crystal.Z <= grip.Z || (frame > 50 && rl.Vector3Distance(previous, crystal) > .05) {
			t.Fatalf("staff flipped at %d: %v -> %v", frame, previous, crystal)
		}
		previous = crystal
	}
	if staffCast(hand, .95) != staffCast(hand, 0) {
		t.Fatal("staff did not settle before next attack")
	}
}
