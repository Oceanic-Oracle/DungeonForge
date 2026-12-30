package simulation

import (
	"math"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Mint the world drop exactly once on a real cleared Morgrave encounter,
// from its authoritative dead body. A wipe deletes the living boss, not
// this dead body; also require a surviving real participant, so a failed
// run, target dummy, other encounter, or training shortcut can never
// manufacture the campaign entitlement.
func (w *World) dropCryptKey(room *dungeon.Room) {
	if w.cryptKey != nil || w.practice != nil || w.Defeat || w.Victory || room == nil || room.Role != dungeon.RoleMiniboss || room.State != dungeon.RoomActive || !w.Dungeon.CampaignCryptKeyRequired() {
		return
	}
	if len(room.Spawns) != 1 || room.Spawns[0].Kind != p.Morgrave {
		return
	}
	survivor := false
	for _, h := range w.Players {
		if !h.Dead {
			survivor = true
			break
		}
	}
	// Match checkGroupWipe: disconnected saves can sustain a paused
	// empty session, but cannot rescue a connected party that all died.
	if !survivor && len(w.Players) == 0 {
		for _, h := range w.saved {
			if !h.Dead {
				survivor = true
				break
			}
		}
	}
	if !survivor {
		return
	}
	var dead *Enemy
	for _, e := range w.Enemies {
		if e.Kind == p.Morgrave && e.Dead && e.HP <= 0 && e.RoomID == room.ID {
			if dead == nil || e.ID < dead.ID {
				dead = e
			}
		}
	}
	if dead == nil {
		return
	}
	at := w.cryptKeyFloor(room, dead.Position)
	w.cryptKey = &p.CryptKeyState{RoomID: room.ID, Position: at, DropTick: w.Tick}
	w.emit(p.Event{Kind: p.EventInfo, RoomID: room.ID, Text: "Morgrave dropped the crypt key."})
}

// Prefer the actual death position exactly. If a body lies on a rim prop,
// threshold or wall, locate nearby safe player-sized floor deterministically.
// No timer, despawn or fragile physics bounce can lose the key behind a
// closed door. Generated arenas guarantee an open central fallback.
func (w *World) cryptKeyFloor(room *dungeon.Room, death p.Vec2) p.Vec2 {
	safe := func(q p.Vec2) bool {
		return room.Bounds.Contains(q) && w.Dungeon.CanOccupy(q, config.PlayerRadius) && w.clearOfDoors(q, room)
	}
	if safe(death) {
		return death
	}
	// Clip even a corrupted far-away body to the real room before
	// nearest-floor search, then sample fine concentric rings in a fixed
	// order. Normally only the first few rings are needed.
	base := p.Vec2{X: max(room.Bounds.Min.X+config.PlayerRadius, min(room.Bounds.Max.X-config.PlayerRadius, death.X)), Y: max(room.Bounds.Min.Y+config.PlayerRadius, min(room.Bounds.Max.Y-config.PlayerRadius, death.Y))}
	if safe(base) {
		return base
	}
	for ring := 1; ring <= 30; ring++ {
		radius := float32(ring) * .15
		for i := 0; i < 32; i++ {
			a := float64(i) * 2 * math.Pi / 32
			q := base.Add(p.Vec2{X: float32(math.Cos(a)) * radius, Y: float32(math.Sin(a)) * radius})
			if safe(q) {
				return q
			}
		}
	}
	// A valid arena has at least one player-sized floor point. Scan
	// the entire interior only on this exceptional path (e.g. corrupt
	// death coordinate or a future unusual room fixture), selecting
	// the closest safe grid point, rather than losing a permanent key.
	best := room.Bounds.Center()
	bestDist := float32(math.MaxFloat32)
	for y := room.Bounds.Min.Y + config.PlayerRadius; y <= room.Bounds.Max.Y-config.PlayerRadius; y += .25 {
		for x := room.Bounds.Min.X + config.PlayerRadius; x <= room.Bounds.Max.X-config.PlayerRadius; x += .25 {
			q := p.Vec2{X: x, Y: y}
			distance := q.Sub(death).Dot(q.Sub(death))
			if distance < bestDist && safe(q) {
				best, bestDist = q, distance
			}
		}
	}
	return best
}

func (w *World) canOpenCrypt(h *Player) bool {
	return w.cryptKey != nil && w.cryptKey.Collected && w.practice == nil && !h.Dead && !w.incapacitated(h) && !w.Defeat && !w.Victory && w.Dungeon.AtCryptGate(h.Position) && !w.inCombat() && !w.waitingForReward()
}

// Automatic pickup requires a living hero and an unobstructed path to
// the key. Opening the door is a separate action at the crypt entrance.
func (w *World) collectCryptKeyAt(h *Player, at p.Vec2) bool {
	k := w.cryptKey
	if k == nil || k.Collected || w.Defeat || w.Victory || h == nil || h.Dead || w.Players[h.ID] != h || w.practice != nil {
		return false
	}
	if w.Dungeon.FindRoom(at) != k.RoomID {
		return false
	}
	delta := k.Position.Sub(at)
	dist := delta.Length()
	if dist > config.CryptKeyPickupRadius {
		return false
	}
	if dist > .0001 && w.Dungeon.GroundReach(k.RoomID, at, delta, dist)+.015 < dist {
		return false
	}
	k.Collected = true
	k.CollectTick = w.Tick
	w.emit(p.Event{Kind: p.EventInfo, PlayerID: h.ID, RoomID: k.RoomID, Text: "The party obtained the crypt key."})
	return true
}
func (w *World) collectCryptKey() {
	if w.cryptKey == nil || w.cryptKey.Collected {
		return
	}
	// Stable first winner if two heroes arrive on the same tick; the
	// entitlement is shared and the pickup event is emitted only once.
	for _, h := range w.sortedPlayers() {
		if w.collectCryptKeyAt(h, h.Position) {
			return
		}
	}
}
func (w *World) collectCryptKeyAlong(h *Player, path []p.Vec2) {
	if w.cryptKey == nil || w.cryptKey.Collected {
		return
	}
	// A dash follows this server-generated collision-clipped polyline.
	// Check real swept proximity, not a straight ray through a wall or
	// a reported destination, even when the end overshoots the pickup.
	for i := 1; i < len(path); i++ {
		a, d := path[i-1], path[i].Sub(path[i-1])
		len2 := d.Dot(d)
		if len2 < .000001 {
			continue
		}
		t := max(float32(0), min(float32(1), w.cryptKey.Position.Sub(a).Dot(d)/len2))
		if w.collectCryptKeyAt(h, a.Add(d.Mul(t))) {
			return
		}
	}
	if len(path) > 0 {
		w.collectCryptKeyAt(h, path[len(path)-1])
	}
}
