package render

import (
	"math"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Sound and sparks share the same contact on the buffered animation clock.
// kingWalkSway pivots around this point, so gait never changes its position.
type kingScrape struct {
	point, velocity p.Vec2
	speed, time     float32
}

func kingScrapeFrame(s p.Snapshot) kingScrape {
	k := s.King
	if k == nil || k.Phase != 1 || k.Action != p.Approach {
		return kingScrape{}
	}
	for _, e := range s.Enemies {
		if e.ID != k.ID || e.Kind != p.Morgrave || e.Dead || e.Velocity.Length() < .05 {
			continue
		}
		s = morgraveClock(s)
		pose := kingPose(s)
		if pose.drag < 1 {
			break // still recovering from a swing
		}
		yaw := float32(math.Atan2(float64(k.Direction.X), float64(k.Direction.Y)))
		root := modelTransform(worldPosition(e.Position, 0), v3(morgraveScale, morgraveScale, morgraveScale), yaw)
		tip := rl.Vector3Transform(pose.along(kingBlade), root)
		return kingScrape{
			point: p.Vec2{X: tip.X, Y: tip.Z}, velocity: e.Velocity,
			speed: min(1, e.Velocity.Length()/config.KingSpeed), time: frameTime(s),
		}
	}
	return kingScrape{}
}

func (b *kingWakeFX) drawScrape(f kingScrape, camera rl.Camera3D) {
	if f.speed == 0 {
		return
	}
	b.scrapeSparks(f, camera)
	b.drawMesh()
}

func (b *kingWakeFX) scrapeSparks(f kingScrape, camera rl.Camera3D) {
	b.count = 0
	b.storage()
	origin := worldPosition(f.point, .036)
	eye := rl.Vector3Normalize(rl.Vector3Subtract(camera.Position, origin))
	dir := f.velocity.Normalize()
	// White-hot contact on the stone, pulsing as the edge catches.
	radius := (.19 + .045*kingSin(79*f.time)) * f.speed
	center := wakeVertex{origin, wakeColor(0xffed96, f.speed)}
	rim := func(i int) wakeVertex {
		a := float32(i) * math.Pi / 4
		return wakeVertex{rl.Vector3Add(origin, v3(kingSin(a)*radius, 0, kingCos(a)*radius)), wakeColor(0xff650b, 0)}
	}
	for i := 0; i < 8; i++ {
		b.tri(center, rim(i), rim(i+1))
	}

	// Sample recent emissions in world space so the bright streaks fall
	// behind the moving tip. Each birth has the same arc at any frame rate.
	const rate = 80
	now := f.time * rate
	for i := 0; i < 24; i++ {
		birth := int(now) - i
		age := (now - float32(birth)) / rate
		seed := faultSeed(uint32(birth) * 0x9e3779b9)
		rise := .84 + 1.82*seed.next()
		life := rise / 9
		if age >= life {
			continue
		}
		scatter := dir.Perp().Mul(5*seed.next() - 2.5).Sub(dir.Mul(.45 + 2.35*seed.next()))
		pos := f.point.Sub(f.velocity.Mul(age)).Add(scatter.Mul(age))
		head := worldPosition(pos, origin.Y+age*(rise-9*age))
		velocity := worldPosition(scatter, rise-18*age)
		fade := (1 - easeKing(age/life)) * f.speed
		width := rl.Vector3Normalize(rl.Vector3CrossProduct(velocity, eye))
		width = rl.Vector3Scale(width, .009+.011*fade)
		tail := rl.Vector3Subtract(head, rl.Vector3Scale(velocity, .045+.048*seed.next()))
		tail.Y = max(.012, tail.Y)
		hot := wakeColor(0xffed9b, fade)
		if age > .065 {
			hot = wakeColor(0xffaa34, fade)
		}
		cool := wakeColor(0xff5406, .16*fade)
		b.quad(wakeVertex{rl.Vector3Add(head, width), hot}, wakeVertex{rl.Vector3Subtract(head, width), hot},
			wakeVertex{rl.Vector3Subtract(tail, width), cool}, wakeVertex{rl.Vector3Add(tail, width), cool})
	}
}
