package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

func NearCurse(s protocol.Snapshot, p protocol.PlayerState) bool {
	return (p.Relics == nil || p.Relics.OfferToken == 0) && s.Curse.Open && !p.Dead && !s.Defeat && !s.Victory && p.RoomID == s.Curse.Room && p.Position.Distance(s.Curse.Position) <= config.InteractionRange
}

// A remote party member may start combat or move the group while the panel is open.
func DealOpen(s protocol.Snapshot, p protocol.PlayerState, token uint64) bool {
	return token != 0 && token == p.Deal.Token && NearCurse(s, p) && !s.RewardOpen(p)
}

func (r *Renderer) drawCurse(s protocol.Snapshot, id protocol.EntityID) {
	if s.Curse.Open {
		r.geometry.drawCursedBasin(s.Curse.Position, r.stylized)
		drawIchor(s.Curse.Position, float64(frameTime(s)), r.stylized == nil)
	}
	for _, p := range s.Players {
		if p.Rune.Due <= s.Tick {
			continue
		}
		pos := p.Rune.Position
		tint := rl.Violet
		if p.ID == id {
			tint = rl.Red
		}
		ring(pos, .14, protocol.RuneRadius, tint)
		ring(pos, .14, protocol.RuneRadius-.045, tint)
		for i := 0; i < 6; i++ {
			dir := radial(float64(i) * math.Pi / 3)
			v := protocol.Vec2{X: dir.X, Y: dir.Z}
			tip := worldPosition(pos.Add(v.Mul(1.4)), .16)
			for _, sign := range []float32{-1, 1} {
				base := pos.Add(v.Mul(1.06)).Add(v.Perp().Mul(.18 * sign))
				rl.DrawCylinderEx(tip, worldPosition(base, .16), .018, .018, 5, tint)
			}
		}
		ring(pos, .15, protocol.RuneRadius*float32(p.Rune.Due-s.Tick)/protocol.RuneDelay, tint)
		rl.DrawCylinderEx(worldPosition(pos, .18), worldPosition(p.Position, 1), .024, .024, 6, tint)
	}
}

func (r *Renderer) curseHUD(s protocol.Snapshot, p protocol.PlayerState) {
	for _, owner := range s.Players {
		if owner.Rune.Due <= s.Tick {
			continue
		}
		v := rl.GetWorldToScreen(worldPosition(owner.Rune.Position, .35), r.camera)
		label := fmt.Sprintf("%s  %.1f", owner.Name, float32(owner.Rune.Due-s.Tick)/protocol.TickRate)
		centerText(label, int32(v.X), int32(v.Y)+14, 17, white)
	}
	c := s.Curse
	if c.Room == "" || p.Dead {
		return
	}
	msg := ""
	if NearCurse(s, p) && (p.Deal.Accepted || p.Deal.Chains) {
		msg = Text("Deal accepted")
	} else if NearCurse(s, p) && p.Deal.Declined {
		msg = Text("Deal declined")
	} else if NearCurse(s, p) && p.Deal.Token == 0 {
		msg = Text("No eligible epic upgrades")
		if p.Resources.MaxHP <= protocol.CurseCost {
			msg = Text("Requires more than 20 max HP")
		}
	} else if c.WithRune && !c.Open {
		if room := r.dungeon.Room(c.Room); room != nil && p.Position.Y >= room.Bounds.Min.Y-8 && p.Position.Y <= room.Bounds.Min.Y+3 && p.Rune.Due == 0 {
			msg = Text("First hit marks you once. Leave the rune within 1.5 s or take 6 damage.")
		}
	}
	if msg != "" {
		w := int32(rl.GetScreenWidth())
		rl.DrawRectangle(0, 123, w, 28, ink)
		rewardLine(msg, w/2, 126, w-24, 18, rl.Violet)
	}
}
