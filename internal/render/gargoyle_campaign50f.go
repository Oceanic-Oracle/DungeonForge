package render

import (
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

func campaignGargoylePedestal(g *PrimitiveGeometry, s *StylizedScene, at p.Vec2, height, lift float32) {
	rig := rigFor(g, s, &g.gargoyle, carveGargoyleActor, rl.MatrixIdentity())
	mat := rl.MatrixMultiply(rl.MatrixScale(1, height, 1), rl.MatrixTranslate(at.X, lift, at.Y))
	rig.draw(gargCampaignBase, mat, 0)
	rig.finish()
}

// The retained solid plinth occupies the original column's 0.72m circle.
// Its shaft and thick top ring visibly obstruct shafts at the normal arrow
// height. Foreground shortening scales plinth and statue together.
func campaignGargoylePier(g *PrimitiveGeometry, s *StylizedScene, c d.Prop, r *d.Room, height float32) {
	dir := r.Bounds.Center().Sub(c.Position)
	yaw := float32(math.Atan2(float64(dir.X), float64(dir.Y)))
	campaignGargoylePedestal(g, s, c.Position, height, 0)
	mat := rl.MatrixMultiply(rl.MatrixScale(.72/.85, height*.72/.85, .72/.85), rl.MatrixTranslate(c.Position.X, .755*height, c.Position.Y))
	drawGargoyleRoot(g, s, p.EnemyState{State: p.GargoyleStone}, 0, true, 0, mat, yaw)
}

// Keep the living sleeping sculpt identical in scale, material and pedestal
// to the architectural pair. Its false solid base retracts into the existing
// floor relief as the creature wakes; it cannot be entered until proximity has
// caused a wake. Active motion/strike geometry remains exactly as in D.
func drawGargoyleInRoom(g *PrimitiveGeometry, s *StylizedScene, dun *d.Dungeon, e p.EnemyState, tick float64) {
	if e.Dead {
		return
	}
	room := dun.Room(e.RoomID)
	if e.State != p.GargoyleStone && e.State != p.GargoyleWake || len(dun.CampaignGargoyleColumns(room)) == 0 {
		drawGargoyle(g, s, e, tick, false, gargPerch(dun, e))
		return
	}
	rise := gargoylePose(e, tick).rise
	scale := float32(.72/.85) + (1-.72/.85)*rise
	dir := room.Bounds.Center().Sub(e.Position)
	yaw := float32(math.Atan2(float64(dir.X), float64(dir.Y)))
	base := 1 - rise
	// Seat floor relief stays fixed. The temporary carved stone disappears
	// into it as it fragments; don't draw two coincident top faces.
	lift := float32(.037) * (1 - rise)
	if base > .075 {
		campaignGargoylePedestal(g, s, e.Position, base, lift)
	}
	if e.State == p.GargoyleWake && !motion.reduced && (s == nil || !s.shadowPass) {
		age := lichFraction(tick, e.PhaseTick, e.ImpactTick)
		for i := range 10 {
			v := radial(float64(i) * 2.399)
			u := max(float32(0), min(float32(1), (age-float32(i%3)*.06)/.83))
			if u <= 0 || u >= 1 {
				continue
			}
			spread := (.66 + .40*u) * (1 - .18*float32(i%2))
			q := rl.Vector3Add(worldPosition(e.Position, .03), v3(v.X*spread, .09+.48*4*u*(1-u), v.Z*spread))
			size := .061 * (1 - .80*u)
			rl.DrawCube(q, size, .75*size, size, rgb([]uint32{gLight, gSlate, gStone}[i%3]))
		}
	}
	root := rl.MatrixMultiply(rl.MatrixTranslate(-e.Position.X, 0, -e.Position.Y), rl.MatrixScale(scale, scale, scale))
	root = rl.MatrixMultiply(root, rl.MatrixTranslate(e.Position.X, .755*base+lift, e.Position.Y))
	drawGargoyleRoot(g, s, e, tick, false, 0, root, yaw)
}
