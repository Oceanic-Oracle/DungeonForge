package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"math"
)

// The encounter clock is independent of ordinary enemy attack and stun timers.
type kingFight struct {
	protocol.KingState
	boss           *Enemy
	nextRitual     uint64
	combo, summons int
	sequence       int
	struck         map[*Player]bool
}

func (e *Enemy) anchored() bool { return e.Kind == protocol.Morgrave || e.Kind == protocol.SummonAltar }
func (e *Enemy) immovable() bool {
	return e.anchored() || e.fusing() || e.Kind == protocol.BoneRat && e.ImpactTick != 0
}

func (k *kingFight) snapshot() *protocol.KingState {
	s := k.KingState
	s.Flanks = append([]protocol.KingWave(nil), k.Flanks...)
	s.Spawns = append([]protocol.Vec2(nil), k.Spawns...)
	if s.Wave != nil {
		v := *s.Wave
		s.Wave = &v
	}
	return &s
}
func (k *kingFight) set(action protocol.KingAction, tick, duration uint64) {
	k.LastAction, k.Contact = "", 0
	if action == protocol.Recover || action == protocol.Exposed {
		k.LastAction, k.Contact = k.Action, tick
	}
	k.Action, k.Start, k.End = action, tick, tick+duration
	if action != protocol.Pull && action != protocol.Hook {
		k.Hooked = 0
	}
	k.boss.Velocity = protocol.Vec2{}
}

func (w *World) startKing(room *dungeon.Room, e *Enemy) {
	n := 0
	center := room.Bounds.Center()
	away := protocol.Vec2{}
	for _, p := range w.sortedPlayers() {
		if !p.Dead {
			n++
			away = away.Add(center.Sub(p.Position))
		}
	}
	e.MaxHP = config.KingHP + float32(max(0, n-1))*(config.KingHP*config.KingExtra)
	e.HP = e.MaxHP
	// Prefer the far side of the central clear space, even with a lateral entrance.
	best := float32(-1)
	for i := -2; i <= 2; i++ {
		for j := -2; j <= 2; j++ {
			pos := center.Add(protocol.Vec2{X: float32(i), Y: float32(j)})
			if !w.Dungeon.CanOccupy(pos, e.Radius) {
				continue
			}
			gap := float32(100)
			for _, p := range w.Players {
				if !p.Dead {
					gap = min(gap, pos.Distance(p.Position))
				}
			}
			score := gap + .2*pos.Sub(center).Dot(away.Normalize())
			if score > best {
				best, e.Position = score, pos
			}
		}
	}
	w.king = &kingFight{boss: e, KingState: protocol.KingState{ID: e.ID, Phase: 1, Direction: away.Mul(-1).Normalize()}}
	w.king.set(protocol.Approach, w.Tick, config.KingIntro)
}

func (w *World) finishKing() {
	w.king.boss.PhaseTick = w.Tick
	w.king.boss.Aim = w.king.boss.Position.Add(w.king.Direction)
	for id, e := range w.Enemies {
		if e != w.king.boss || !e.Dead {
			delete(w.Enemies, id)
		}
	}
	clear(w.Traps)
	clear(w.Projectiles)
	w.Areas = nil
	w.king = nil
}

func (w *World) removeAltar() {
	k := w.king
	delete(w.Enemies, k.Altar)
	k.Altar = 0
	k.Spawns = nil
}

func (w *World) kingPhase() {
	k := w.king
	hp := k.boss.HP / k.boss.MaxHP
	phase := 1
	if hp <= config.KingThird {
		phase = 3
	} else if hp <= config.KingSecond {
		phase = 2
	}
	if phase <= k.Phase {
		return
	}
	w.removeAltar()
	k.PhaseStart = w.Tick
	k.Phase = phase
	k.Wave, k.Flanks, k.struck = nil, nil, nil
	k.combo, k.sequence = 0, 0
	k.nextRitual = w.Tick
	k.set(protocol.Approach, w.Tick, config.KingAdvance)
}

func (w *World) freeSummon(pos protocol.Vec2) bool {
	e := w.king.boss
	if w.Dungeon.FindRoom(pos) != e.RoomID || !w.Dungeon.CanOccupy(pos, .6) || !w.Dungeon.LineClear(e.Position, pos) {
		return false
	}
	for _, p := range w.targets() {
		if !p.Dead && p.Position.Distance(pos) < 1.25 {
			return false
		}
	}
	for _, other := range w.Enemies {
		if !other.Dead && other.Position.Distance(pos) < other.Radius+.65 {
			return false
		}
	}
	return true
}

func (w *World) beginRitual() bool {
	k := w.king
	k.nextRitual = w.Tick + config.KingPeriod
	count, alive := 0, 0
	for id, e := range w.Enemies {
		if e.Dead && e.Kind == protocol.SkeletonWarrior {
			delete(w.Enemies, id)
			continue
		}
		if e.Kind == protocol.SkeletonWarrior {
			count++
		}
	}
	for _, p := range w.Players {
		if !p.Dead {
			alive++
		}
	}
	need := 1
	if alive >= config.KingDoubleSummon {
		need = 2
	}
	need = min(need, config.KingLimit-count)
	if need <= 0 {
		return false
	}
	// Reserve several marked sites so a hero can stand on the primary one.
	var sites []protocol.Vec2
	for i := 0; i < 16; i++ {
		a := float64((4+i*5)%16) * math.Pi / 8
		pos := k.boss.Position.Add(protocol.Vec2{X: float32(math.Cos(a)) * config.KingAltarRange, Y: float32(math.Sin(a)) * config.KingAltarRange})
		if !w.freeSummon(pos) {
			continue
		}
		sites = append(sites, pos)
		if len(sites) == need+2 {
			break
		}
	}
	if len(sites) < need {
		return false
	}
	k.Altar = w.spawnEnemy(w.Dungeon.Room(k.boss.RoomID), dungeon.Spawn{Kind: protocol.SummonAltar, Position: sites[0]}).ID
	k.Spawns = sites
	k.summons = need
	k.combo = 0
	if k.Action == protocol.Shockwave {
		k.Flanks = nil
	}
	k.set(protocol.Ritual, w.Tick, config.KingRitual)
	return true
}

func (w *World) resolveRitual() {
	k := w.king
	if !w.Enemies[k.Altar].Dead {
		if w.Tick < k.End {
			return
		}
		delete(w.Enemies, k.Altar)
		for _, pos := range k.Spawns {
			if w.freeSummon(pos) {
				w.spawnEnemy(w.Dungeon.Room(k.boss.RoomID), dungeon.Spawn{Kind: protocol.SkeletonWarrior, Position: pos}).PhaseTick = w.Tick
				k.summons--
				if k.summons == 0 {
					break
				}
			}
		}
	}
	w.removeAltar()
	k.set(protocol.Recover, w.Tick, config.KingRecovery)
}

func kingSector(delta, dir protocol.Vec2) bool {
	d := delta.Length()
	return d <= config.KingSweepRadius && delta.Dot(dir)+.00001 >= d*config.KingSweepCos
}

const kingWaveStep = config.KingWaveSpeed * config.FixedDelta

// Work in the moving front's frame. If it reaches the wall early, only
// the same fraction of the hero's movement can intersect the wave.
func crossesKingWave(v *protocol.KingWave, start, end protocol.Vec2) bool {
	travel := min(v.Distance+kingWaveStep, v.Length) - v.Distance
	delta := start.Sub(v.Origin)
	motion := end.Sub(start).Mul(min(1, (v.Length-v.Distance)/kingWaveStep))
	gap := delta.Dot(v.Direction) - v.Distance
	closing := travel - motion.Dot(v.Direction)
	side := v.Direction.Perp()
	if closing == 0 {
		// A target riding the front can enter the strip from either side.
		a, b := delta.Dot(side), delta.Add(motion).Dot(side)
		return gap == 0 && min(a, b) <= config.KingWaveHalf && max(a, b) >= -config.KingWaveHalf
	}
	t := gap / closing
	if t < 0 || t > 1 {
		return false
	}
	offset := delta.Add(motion.Mul(t)).Dot(side)
	return offset >= -config.KingWaveHalf && offset <= config.KingWaveHalf
}

func (w *World) moveWave(waveStart map[*Player]protocol.Vec2) {
	k := w.king
	if k.Action == protocol.Shockwave {
		return
	}
	if k.Wave != nil && w.advanceFront(k.Wave, waveStart) {
		k.Wave = nil
	}
	active := k.Flanks[:0]
	for _, v := range k.Flanks {
		if !w.advanceFront(&v, waveStart) {
			active = append(active, v)
		}
	}
	k.Flanks = active
}

func (w *World) advanceFront(v *protocol.KingWave, waveStart map[*Player]protocol.Vec2) bool {
	k := w.king
	for _, p := range w.targets() {
		start, ok := waveStart[p]
		if ok && !k.struck[p] && crossesKingWave(v, start, p.Position) && w.Dungeon.LineClear(v.Origin, p.Position) {
			k.struck[p] = true
			w.damagePlayerAlong(p, config.KingWaveDamage, v.Direction)
		}
	}
	v.Distance = min(v.Length, v.Distance+kingWaveStep)
	return v.Distance >= v.Length
}

func (w *World) releaseKing() {
	k := w.king
	e := k.boss
	if k.Action == protocol.Sweep {
		for _, p := range w.targets() {
			if kingSector(p.Position.Sub(e.Position), k.Direction) && w.Dungeon.LineClear(e.Position, p.Position) {
				w.damagePlayerAlong(p, config.KingSweepDamage, p.Position.Sub(e.Position))
			}
		}
	} else {
		k.Wave = &protocol.KingWave{Origin: e.Position, Direction: k.Direction, Length: k.Length}
		k.struck = make(map[*Player]bool)
	}
	w.kingRecovery(false)
}

// Resolve only after all friendly damage so crossing a threshold on the
// impact tick cancels the telegraph before any hits are applied.
func (w *World) resolveKing(waveStart map[*Player]protocol.Vec2) {
	k := w.king
	if k == nil || k.boss.Dead {
		return
	}
	w.kingPhase()
	w.moveWave(waveStart)
	if k.Action == protocol.Ritual {
		w.resolveRitual()
		return
	}
	if k.Phase == 2 && w.Tick >= k.nextRitual && w.beginRitual() {
		return
	}
	if k.Action == protocol.Pull || k.Action == protocol.Shoulder {
		w.moveKingAttack()
		return
	}
	e := k.boss
	if k.Action == protocol.Approach {
		target := w.selectTarget(e)
		if target == nil {
			return
		}
		delta := target.Position.Sub(e.Position)
		dir := delta.Normalize()
		if dir == (protocol.Vec2{}) {
			dir = protocol.Vec2{Y: 1}
		}
		k.Direction = dir
		e.Aim = e.Position.Add(dir)
		if w.Tick < k.End {
			e.Velocity = protocol.Vec2{}
			if delta.Length() > config.KingStopRange && w.Time >= e.RootUntil {
				speed := float32(config.KingSpeed)
				if e.SlowUntil > w.Time {
					speed *= config.KingSlowFactor
				}
				e.Velocity = dir.Mul(speed)
				e.Position = w.Dungeon.Move(e.Position, e.Velocity.Mul(config.FixedDelta), e.Radius)
			}
			return
		}
		w.windKing(target)
		return
	}
	if w.Tick < k.End {
		return
	}
	switch k.Action {
	case protocol.Roar, protocol.Brace, protocol.Hook:
		w.commitKing()
	case protocol.Sweep, protocol.Shockwave:
		w.releaseKing()
	default:
		duration := uint64(config.KingAdvance)
		if k.combo != 0 {
			duration = 0
		}
		k.set(protocol.Approach, w.Tick, duration)
	}
}
