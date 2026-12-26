package simulation

import (
	"math"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
)

// Sample through moveHero so sliding, doors and the party gate constrain
// both the destination and the effects. Keep only the ends of straight runs.
func (w *World) dashPath(start, dir protocol.Vec2) []protocol.Vec2 {
	return w.dashPathDistance(start, dir, config.DashDistance)
}

func (w *World) dashPathDistance(start, dir protocol.Vec2, distance float32) []protocol.Vec2 {
	n := int(math.Ceil(float64(distance / .12)))
	step := dir.Mul(distance / float32(n))
	path := []protocol.Vec2{start}
	var previous protocol.Vec2
	for i := 0; i < n; i++ {
		pos := path[len(path)-1]
		next := w.moveHero(pos, step)
		delta := next.Sub(pos)
		// Recovery of a player already beyond a reward gate isn't a dash.
		if next == pos || delta.Length() > step.Length()+.0001 {
			break
		}
		if len(path) > 1 && delta.Sub(previous).Length() < .00002 {
			path[len(path)-1] = next
		} else {
			path = append(path, next)
		}
		previous = delta
		// Stop at the first safe gathering point until this tick resolves competing entries.
		if r := w.Dungeon.Room(w.Dungeon.FindRoom(next)); r != nil && r.State == dungeon.RoomIdle && !w.clearOfDoors(pos, r) && w.clearOfDoors(next, r) {
			break
		}
	}
	return path
}

func (w *World) onDashPath(path []protocol.Vec2, target protocol.Vec2) bool {
	for i := 1; i < len(path); i++ {
		a := path[i-1]
		d := path[i].Sub(a)
		t := max(float32(0), min(float32(1), target.Sub(a).Dot(d)/d.Dot(d)))
		closest := a.Add(d.Mul(t))
		if closest.Distance(target) <= config.DashPathRadius && w.Dungeon.LineClear(closest, target) {
			return true
		}
	}
	return false
}

func (w *World) applyDash(p *Player, path []protocol.Vec2) {
	rare, epic := p.Upgrades.Dash("Rare"), p.Upgrades.Dash("Epic")
	switch p.Class {
	case protocol.Guardian:
		if rare {
			p.ShieldUntil = max(p.ShieldUntil, w.Time+config.DashShieldSeconds)
		}
		if epic {
			for _, e := range w.Enemies {
				if !e.targetable() || e.anchored() || !w.onDashPath(path, e.Position) {
					continue
				}
				e.interrupt(w.Tick)
				e.State = "stunned"
				e.StateLeft = max(e.StateLeft, config.DashStunSeconds)
			}
		}
	case protocol.Ranger:
		dir := path[len(path)-1].Sub(path[0]).Normalize()
		if rare {
			w.applySkillStats(p, protocol.Snare, dir, p.Position, config.SkillStats(protocol.Snare, config.Classes[p.Class].Abilities[protocol.Snare], nil))
		}
		if epic {
			p.EmpoweredArrow = true
		}
		if p.Upgrades.Dash("Legendary") {
			w.spawnDecoy(p, dir)
		}
	case protocol.Cleric:
		if rare {
			w.Areas = append(w.Areas, zone{Area: protocol.Area{Skill: protocol.Dash, Path: path, Radius: config.DashPathRadius, Until: w.Time + config.TrailSeconds}, owner: p.ID, next: w.Time + 1, interval: 1})
		}
		if epic {
			for _, ally := range w.Players {
				if ally != p && !ally.Dead && w.onDashPath(path, ally.Position) {
					ally.ShieldUntil = max(ally.ShieldUntil, w.Time+config.AllyShieldSeconds)
				}
			}
		}
	}
}

func (w *World) spawnDecoy(p *Player, dir protocol.Vec2) {
	for id, g := range w.Ghosts {
		if g.Decoy && g.Owner == p.ID {
			delete(w.Ghosts, id)
		}
	}
	id := w.newID()
	w.Ghosts[id] = &Player{ID: id, Owner: p.ID, Class: p.Class, Decoy: true, Side: 1, Position: p.Position, Aim: dir, Expires: w.Time + config.DecoySeconds, Resources: protocol.Resources{HP: config.DecoyHP, MaxHP: config.DecoyHP}}
}

func (w *World) moveDecoy(g *Player, dt float32) {
	g.Velocity = protocol.Vec2{}
	if g.StunnedUntil > w.Time || g.RootedUntil > w.Time || dt <= 0 {
		return
	}
	speed := float32(config.DecoySpeed)
	if g.SlowUntil > w.Time {
		speed *= .45
	}
	old := g.Position
	g.Position = w.Dungeon.Move(old, g.Aim.Perp().Mul(g.Side*speed*dt), config.PlayerRadius)
	if old == g.Position {
		g.Side = -g.Side
	}
	g.Velocity = g.Position.Sub(old).Mul(1 / dt)
}
