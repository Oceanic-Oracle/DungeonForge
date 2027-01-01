package render

import (
	"dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"image/color"
	"math"
)

func hitAge(s protocol.Snapshot, tick uint64) float32 {
	if tick > s.Tick {
		return -1
	}
	return float32(s.Tick-tick)/protocol.TickRate + s.FrameOffset
}

// Enemy boss motion uses a buffered server clock. Damage numbers, sparks
// and reactions for those confirmed hits must use that exact same clock.
func combatHitAge(s protocol.Snapshot, h protocol.HitEffect) float32 {
	bossTarget := false
	if s.King != nil && h.TargetID == s.King.ID || s.Lich != nil && h.TargetID == s.Lich.ID {
		bossTarget = true
	} else {
		for _, e := range s.Enemies {
			if e.ID == h.TargetID && (e.Kind == protocol.Morgrave || e.Kind == protocol.Lich || e.Kind == protocol.LichAnchor) {
				bossTarget = true
				break
			}
		}
	}
	if !h.Boss && !bossTarget {
		return hitAge(s, h.Tick)
	}
	// Lead is the exact fractional tick at which the swept blade (or
	// rushing body) first intersected the victim in the server step.
	now := float64(s.Tick) + float64(s.FrameOffset)*protocol.TickRate
	if s.SwarmTick > 0 {
		now = s.SwarmTick
	}
	return float32(now-float64(h.Tick)+float64(max(0, min(1, h.BossLead)))) / protocol.TickRate
}

type swordImpact struct {
	origin, tangent point3
	metal           bool
}

func impactAt(s protocol.Snapshot, hit protocol.HitEffect) swordImpact {
	t := swordTangent(hit.Sword)
	height, radius := float32(1.26), float32(.27)
	metal := false
	for _, e := range s.Enemies {
		if e.ID != hit.TargetID {
			continue
		}
		switch e.Kind {
		case protocol.SkeletonWarrior, protocol.Spearman, protocol.Shieldbearer, protocol.PossessedKnight:
			metal, height, radius = true, 1.29, .33
		case protocol.Morgrave:
			metal, height, radius = true, 1.55, .52
		case protocol.CaveSpider:
			height, radius = .49, .27
			if e.Spider != nil {
				height += e.Spider.Lift
			}
		case protocol.ExplodingSkull:
			height = .85
		}
		break
	}
	if hit.Low {
		height, radius = .32, .13
	}
	// Use the struck side of the target at the damage tick. The enemy
	// may already have moved (or died) by the time the packet arrives.
	origin := hit.Position.Sub(hit.Sword.Direction.Normalize().Mul(radius)).Sub(protocol.Vec2{X: t.X, Y: t.Z}.Mul(radius * .44))
	return swordImpact{worldPosition(origin, height), t, metal}
}

// Evaluate the same burst from the hit ID and server age on every frame.
// No spawn queue to replay on duplicate snapshots or graphics mode changes.
func drawSwordImpact(s protocol.Snapshot, hit protocol.HitEffect, age float32) {
	const life = .26
	if age < 0 || age >= life {
		return
	}
	impact := impactAt(s, hit)
	fade := 1 - age/life
	strength := float32(1)
	if hit.Heavy || hit.Sword.Kill {
		strength = 1.3
	}
	for i := 0; i < 9; i++ {
		angle := float64(i)*2.4 + float64(hit.ID)
		speed := strength * (1.1 + .45*float32(i%3))
		v := rl.Vector3Scale(impact.tangent, speed)
		v.X += float32(math.Cos(angle)) * 1.65
		v.Z += float32(math.Sin(angle)) * 1.65
		v.Y += float32(i%5)*.84 - .5
		// Start across a small patch of the surface, even on the first frame.
		pos := rl.Vector3Add(impact.origin, rl.Vector3Scale(v, age+.024))
		pos.Y -= 7 * age * age
		if pos.Y < .02 {
			continue
		}
		if impact.metal {
			col := rl.Fade(rgb(0xffaf42), fade)
			if i%3 == 0 {
				col = rl.Fade(rgb(0xfff1b0), fade)
			}
			v.Y -= 14 * age
			tip := rl.Vector3Add(pos, rl.Vector3Scale(v, .075*fade))
			rl.DrawCylinderEx(pos, tip, .023*strength*fade, 0, 4, col)
		} else {
			size := (.060 + .017*float32(i%3)) * strength * fade
			rl.DrawCubeV(pos, v3(size, size*.74, size*1.35), rl.Fade(boneColor, fade))
		}
	}
}

func (r *Renderer) drawHitEffects3D(snapshot protocol.Snapshot) {
	for _, hit := range snapshot.Hits {
		if hit.Sword != nil {
			drawSwordImpact(snapshot, hit, combatHitAge(snapshot, hit))
			continue
		}
		age := combatHitAge(snapshot, hit)
		if age < 0 || age > .6 {
			continue
		}
		if _, player := LocalPlayer(snapshot, hit.TargetID); player {
			r.geometry.spearImpact(snapshot, hit, age)
			drawPlayerSparks(hit, age)
			continue
		}
		fade := 1 - age/.6
		tint := color.RGBA{R: 245, G: 220, B: 150, A: uint8(230 * fade)}
		if hit.Heavy {
			tint = color.RGBA{R: 255, G: 135, B: 55, A: uint8(245 * fade)}
		}
		for index := 0; index < 7; index++ {
			angle := float64(index)*math.Pi*2/7 + float64(hit.ID)
			distance := age * (1.5 + float32(index%3)*.35)
			position := protocol.Vec2{X: hit.Position.X + float32(math.Cos(angle))*distance, Y: hit.Position.Y + float32(math.Sin(angle))*distance}
			height := float32(1) + float32(index%2)*.25 + age*(1.2-float32(index)*.08)
			if hit.Low {
				height -= .68
			}
			size := float32(.1)
			if hit.Heavy {
				size = .15
			}
			r.geometry.Draw(ShapeCube, worldPosition(position, height), rl.Vector3{X: size, Y: size, Z: size}, angle32(angle), tint)
		}
	}
}
func angle32(value float64) float32 { return float32(value) }
func (r *Renderer) drawDamageNumbers(snapshot protocol.Snapshot, localID protocol.EntityID, reserved []rl.Rectangle) {
	type numberVisual struct {
		text             string
		size             int32
		tint             color.RGBA
		player, absorbed bool
	}
	if len(snapshot.Hits) == 0 {
		r.numberPlates.reset()
		return
	}
	visuals := make(map[protocol.EntityID]numberVisual, len(snapshot.Hits))
	specs := make([]enemyPlateSpec, 0, len(snapshot.Hits))
	for _, hit := range snapshot.Hits {
		age := combatHitAge(snapshot, hit)
		if age < 0 || age > .6 {
			continue
		}
		var point rl.Vector2
		tint := color.RGBA{R: 255, G: 230, B: 170, A: uint8(255 * (1 - age/.6))}
		if hit.TargetID == localID {
			tint = color.RGBA{R: 255, G: 105, B: 85, A: uint8(255 * (1 - age/.6))}
		}
		size := int32(22)
		if hit.Heavy {
			size = 28
		}
		target, player := LocalPlayer(snapshot, hit.TargetID)
		if player {
			// Leave the torso and bar visible. Stack only the three newest
			// numbers per hero, even when several bites land on one tick.
			row := 0
			for _, other := range snapshot.Hits {
				if other.TargetID == hit.TargetID && other.ID > hit.ID && other.Tick <= snapshot.Tick {
					row++
				}
			}
			if row >= 3 {
				continue
			}
			point = r.playerBarPoint(snapshot, target)
			point.Y -= float32(size+7) + 32*float32(row) + age*32
		} else {
			base := float32(1.8)
			if hit.Low {
				base = 1.2
			}
			point = rl.GetWorldToScreen(worldPosition(hit.Position, base+age*.9), r.camera)
		}
		// The sword and its legendary wave can both damage the same target
		// on one tick. Keep both confirmed amounts legible.
		if hit.Sword != nil {
			for _, other := range snapshot.Hits {
				if other.Tick == hit.Tick && other.TargetID == hit.TargetID && other.Sword == nil {
					point.Y -= float32(size + 17)
					break
				}
			}
		}
		amount, sign := hit.Damage, "-"
		absorbed := fullyAbsorbed(hit)
		if absorbed {
			amount, sign = hit.Absorbed, ""
			tint = rl.Fade(absorbTint, 1-age/.6)
			point.X += 10
		}
		text := fmt.Sprintf("%s%.0f", sign, amount)
		if player && amount > 0 && amount < .5 {
			text = fmt.Sprintf("%s%.1g", sign, amount)
		}
		priority := plateOrdinary
		if player {
			priority = plateFocus
		}
		if hit.TargetID == localID {
			priority = plateHero
		}
		spec := enemyPlateSpec{id: hit.ID, anchor: point, width: float32(rl.MeasureText(text, size)) + 2, below: float32(size + 2), priority: priority}
		if absorbed {
			spec.leftExtra = 20
		}
		specs = append(specs, spec)
		visuals[hit.ID] = numberVisual{text: text, size: size, tint: tint, player: player, absorbed: absorbed}
	}
	// All numbers receive actual text extents, including a blocked hit's
	// icon and player shadow. They yield to action and health plates; no
	// arithmetic or source changes to the confirmed hit packets.
	for _, placement := range r.numberPlates.pack(specs, reserved, float32(rl.GetScreenWidth()), float32(rl.GetScreenHeight()), nil) {
		v := visuals[placement.spec.id]
		point := placement.point
		x := int32(point.X) - rl.MeasureText(v.text, v.size)/2
		if v.absorbed {
			drawAbsorbShield(float32(x)-12, point.Y+10, v.tint)
		}
		if v.player {
			rl.DrawText(v.text, x+1, int32(point.Y)+2, v.size, rl.Fade(rl.Black, float32(v.tint.A)/255))
		}
		rl.DrawText(v.text, x, int32(point.Y), v.size, v.tint)
	}
}
