package render

import (
	"math"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// A green ward beam is shown ONLY for a real, currently channeling
// skeleton cleric whose authoritative HealTargetID is the active Lich.
// A hit, interruption, target change or completed heal ends the beam --
// no local guess from HP changes and no fabricated success flash.
func lichWardHeal(s p.Snapshot, e p.EnemyState) bool {
	return s.Lich != nil && !e.Dead && e.Kind == p.SkeletonCleric && e.State == "heal" && e.HealTargetID == s.Lich.ID
}

// The Lich room has its own meaningful contact and spell effects. The
// legacy expanding floor circle is only a cosmetic accent on generic
// damage, and resembles an attack from the boss when we strike him.
// Suppress it only within this encounter; retain all ordinary hit sparks,
// feedback, sword trails, damage numbers and other-room accents.
func lichSuppressHitRing(s p.Snapshot, h p.HitEffect) bool {
	if s.Lich == nil {
		return false
	}
	if h.TargetID == s.Lich.ID {
		return true
	}
	var room p.RoomID
	for _, e := range s.Enemies {
		if e.ID == s.Lich.ID && e.Kind == p.Lich {
			room = e.RoomID
			break
		}
	}
	if room == "" {
		return false
	}
	for _, e := range s.Enemies {
		if e.ID == h.TargetID && e.RoomID == room {
			return true
		}
	}
	for _, hero := range s.Players {
		if hero.ID == h.TargetID && hero.RoomID == room {
			return true
		}
	}
	return false
}

// In the stylized backend the staff crystal is the actual animated grip
// socket used by the skeletal-cleric equipment pass. The per-actor pose
// from that very frame is already retained, so no additional animation
// evaluation or allocations are required. The voxel top matches its own
// existing staff (and body reaction) exactly.
func (g *lichSpellMesh) wardClericSocket(s p.Snapshot, e p.EnemyState) point3 {
	yaw := float32(math.Atan2(float64(e.Aim.X-e.Position.X), float64(e.Aim.Y-e.Position.Y)))
	reaction := enemyReaction(s, e)
	base := worldPosition(e.Position, summonHeight(e, s.Tick))
	if g.scene != nil {
		const name = "skeleton_cleric"
		rig := g.scene.cryptActors[name]
		pose := g.scene.actorPoses[e.ID]
		if rig != nil && pose != nil && rig.grip >= 0 && rig.grip < len(pose.last) {
			grip := pose.last[rig.grip]
			grip.Translation = rl.Vector3Scale(grip.Translation, g.scene.placements[name].scale.Y)
			if !rig.dead && rig.head < len(pose.last) && rig.hip < len(pose.last) {
				lift := rl.Vector3Scale(rl.Vector3Subtract(pose.last[rig.head].Translation, pose.last[rig.hip].Translation), .151)
				grip.Translation = rl.Vector3Add(grip.Translation, lift)
			}
			grip.Translation = reaction.local(yaw).joint(rig, rig.grip, grip.Translation)
			equip := socketMatrix(grip, v3(0, 0, 1), 0)
			root := modelTransform(base, v3(1, 1, 1), yaw)
			return rl.Vector3Transform(v3(0, crystalHeight, 0), rl.MatrixMultiply(equip, root))
		}
		return modelPoint(rl.Vector3Add(base, reaction.weapon), yaw, .52, 1.78, .10)
	}
	base.Y += modelBob(e.Velocity, e.ID)
	return modelPoint(rl.Vector3Add(base, reaction.weapon), yaw, .55, 1.90, 0)
}

func (g *lichSpellMesh) wardClericHeals(s p.Snapshot, boss p.EnemyState, core point3, now float64) {
	for _, e := range s.Enemies {
		if !lichWardHeal(s, e) || e.RoomID != boss.RoomID || e.Position.Distance(boss.Position) > config.LichWardHealRange+.10 {
			continue
		}
		progress := float32(.55)
		if e.PhaseTick != 0 {
			age := now - float64(e.PhaseTick)
			if age < 0 || age >= config.LichWardHealTicks+1 {
				continue
			}
			progress = min(1, float32(age)/config.LichWardHealTicks)
		}
		at := g.wardClericSocket(s, e)
		time := float32(now/p.TickRate) + float32(e.ID%31)*.17
		// Gold-green is reserved for restorative channeling, teal for
		// living crystals, lilac for the dangerous soul-siphon/curse.
		alpha := .66 + .26*swingEase(progress)
		g.tether(at, core, time, alpha, .095, 0xb6f3a5, false)
		g.glow(at, .22, .26, alpha*.50, 0xe0f3ae)
		g.glow(core, .25, .30, alpha*.31, 0xc3eeb3)
	}
}
