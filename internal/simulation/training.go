package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"fmt"
	"maps"
	"math/rand"
	"slices"
)

type trainingSession struct {
	p.TrainingState
	altarUsed     bool
	altarRevision int
	curse         string
	before        *Player
	fallen        bool
	allies        map[p.EntityID]bool
}

func (w *World) EnableTraining(curse string) {
	w.practice = &trainingSession{TrainingState: p.TrainingState{Epoch: 1, Drop: p.Feather, Rank: 1}, curse: curse, allies: map[p.EntityID]bool{}}
	if curse != "off" {
		w.bloodRoom = "curse"
		w.curse = p.Curse{Room: "curse", WithRune: curse != "deal", Position: w.Dungeon.Room("curse").Bounds.Center().Add(p.Vec2{Y: 4})}
	}
}

func trainingCopy(hero *Player) *Player {
	q := &Player{
		awakening:     p.Awakening{Current: hero.awakening.Current},
		BasicProgress: hero.BasicProgress, EmpoweredArrow: hero.EmpoweredArrow,
		Name: hero.Name, Class: hero.Class, Level: hero.Level,
		Position: hero.Position, Aim: hero.Aim, RoomID: hero.RoomID, Resources: hero.Resources,
		Upgrades: maps.Clone(hero.Upgrades), Skills: maps.Clone(hero.Skills), Cooldowns: make(map[p.SkillID]float32), Used: map[string]bool{},
		Relics: hero.Relics, RewardHistory: slices.Clone(hero.RewardHistory)}
	q.deal.Chains = hero.deal.Chains
	q.Relics.History = slices.Clone(hero.Relics.History)
	return q
}

// Rebuild transient combat state from the same layout without changing the
// connection, run ID, or monotonic snapshot clock.
func (w *World) resetTraining(hero *Player, cmd string, class p.ClassID) error {
	t := w.practice
	d, err := dungeon.TrainingLayout(w.seed).NewDungeon()
	if err != nil {
		return err
	}
	next := newWorld(w.seed, d)
	next.Tick, next.Time = w.Tick, w.Time
	next.EnableTraining(t.curse)
	next.practice.TrainingState = t.TrainingState
	next.practice.Epoch++
	next.practice.altarRevision = t.altarRevision + 1
	next.practice.altarUsed = t.altarUsed && cmd != "center"
	if cmd == "reset" || cmd == "class" {
		if cmd == "reset" {
			class = hero.Class
		}
		if err := next.AddPlayer(hero.ID, hero.Name, class); err != nil {
			return err
		}
	} else {
		q := trainingCopy(hero)
		q.Position = d.Start
		q.RoomID = "hub"
		if cmd == "repeat" && t.before != nil {
			q = trainingCopy(t.before)
			q.Cooldowns = maps.Clone(t.before.Cooldowns)
			q.DashCooldown = t.before.DashCooldown
			q.AttackCooldown = t.before.AttackCooldown
		} else if q.Resources.HP <= 0 {
			q.Resources.HP = q.Resources.MaxHP
		}
		q.ID = hero.ID
		next.Players[q.ID] = q
		if cmd == "repeat" && t.fallen {
			next.addTrainee(q, d.Start, true)
		}
	}
	next.Players[hero.ID].LastActionSequence = hero.LastActionSequence
	*w = *next
	return nil
}

func (w *World) trainingAction(hero *Player, a p.Action) error {
	t := w.practice
	invalid := fmt.Errorf("invalid training command")
	if t == nil || t.allies[hero.ID] {
		return invalid
	}
	switch a.Command {
	case "repeat", "center", "reset":
		return w.resetTraining(hero, a.Command, "")
	case "immortal":
		t.Immortal = !t.Immortal
		return nil
	case "cleanse":
		allowed := hero.RoomID == "spirits" || hero.RoomID == "hub" && !w.inCombat()
		if !allowed || hero.Dead || w.Defeat || w.Victory || w.Dungeon.FindRoom(hero.Position) != hero.RoomID {
			return invalid
		}
		w.cleanse(hero)
		return nil
	case "infect_ally":
		room := w.Dungeon.Room("ghoul")
		if hero.Dead || hero.RoomID != "ghoul" || room == nil || room.State != dungeon.RoomActive || len(t.allies) != 0 {
			return invalid
		}
		ally := w.addTrainee(hero, hero.Position, false)
		if !w.placeAlly(room, hero, ally) {
			delete(w.Players, ally.ID)
			delete(t.allies, ally.ID)
			return invalid
		}
		ally.InvulnerableUntil = float32(w.Tick+8*p.TickRate+1) * config.FixedDelta
		w.applyCondition(ally, p.Infection, 0, 8*p.TickRate)
		return nil
	case "restore":
		if hero.Dead {
			return invalid
		}
		r := &hero.Resources
		r.HP, r.Mana, r.Ordinary, r.Heavy = r.MaxHP, r.MaxMana, r.MaxOrdinary, r.MaxHeavy
		clear(hero.Cooldowns)
		hero.DashCooldown = 0
		hero.AttackCooldown = 0
		return nil
	case "wound":
		if hero.RoomID != "yard" {
			return invalid
		}
		for id := range t.allies {
			q := w.Players[id]
			if !q.Dead {
				q.Resources.HP = q.Resources.MaxHP * .2
			}
		}
		return nil
	}
	if hero.RoomID != "hub" || hero.Dead || w.inCombat() {
		return invalid
	}
	skills := config.UpgradeableSkills[hero.Class]
	all := append([]p.SkillID{p.BasicAttack, p.Dash}, skills...)
	switch a.Command {
	case "conditions", "stun":
		if w.Defeat || w.Victory || w.Dungeon.FindRoom(hero.Position) != "hub" {
			return invalid
		}
		switch a.Command {
		case "conditions":
			w.applyCondition(hero, p.Fear, 0, 2*p.TickRate)
			w.applyCondition(hero, p.Silence, 0, 5*p.TickRate)
			w.applyCondition(hero, p.Weakness, 0, 8*p.TickRate)
			w.applyCondition(hero, p.Infection, 0, 45*p.TickRate)
		case "stun":
			w.applyCondition(hero, p.Stun, 0, 23)
		}
	case "passive", "unpassive":
		v := a.Passive
		if hero.Resources.HP <= 0 || w.Defeat || w.Victory || hero.Offer.Token != 0 || w.Dungeon.FindRoom(hero.Position) != "hub" {
			return invalid
		}
		if a.Command == "passive" {
			if v.Level < 1 || v.Level > 3 || !slices.Contains(config.Passives[hero.Class], v.ID) {
				return invalid
			}
		} else if v != (p.Passive{}) {
			return invalid
		}
		hero.awakening.Current = v
		hero.passive = passiveCombat{}
		t.altarRevision++
	case "class":
		return w.resetTraining(hero, "class", a.Class)
	case "lich":
		// Presets are server-authoritative practice shortcuts, never accepted in
		// ordinary lobbies, mid-combat or while a reward is pending. Re-enter
		// through normal room activation so gates and checkpoints work as usual.
		if a.Choice < 1 || a.Choice > 3 || w.Victory || w.Defeat || w.waitingForReward() || w.Dungeon.FindRoom(hero.Position) != "hub" {
			return invalid
		}
		room := w.Dungeon.Room("lich")
		edges := w.Dungeon.Neighbors("lich")
		if room == nil || room.Visited || len(edges) != 1 {
			return invalid
		}
		door := w.Dungeon.Opening(edges[0])
		// Start on the entrance side, within sight of the caster even at the
		// default zoom on an 800×540 window. Physical entry still uses the door.
		pos := room.Bounds.Center().Sub(door.Inward.Mul(6.5))
		if !w.Dungeon.CanOccupy(pos, config.PlayerRadius) || !w.clearOfDoors(pos, room) {
			return invalid
		}
		// Cutting to the arena is a scene change: discard input queued for the
		// hub and snap the client camera instead of flying through two walls.
		t.Epoch++
		t.LichPhase = a.Choice
		hero.Position, hero.RoomID = pos, room.ID
		hero.Velocity, hero.Input.Move = p.Vec2{}, p.Vec2{}
		hero.Aim = room.Bounds.Center().Sub(pos).Normalize()
		hero.Input.Aim = hero.Aim
	case "boss":
		if a.Choice < 0 || a.Choice > 3 {
			return invalid
		}
		t.Boss = a.Choice
	case "fallen":
		if len(t.allies) == 0 {
			w.addTrainee(hero, hero.Position.Add(p.Vec2{X: 2}), true)
		}
	case "bind":
		if !validSlot(a.Slot) || !slices.Contains(skills, a.Upgrade.Ability) {
			return invalid
		}
		for k, v := range hero.Skills {
			if v == a.Upgrade.Ability {
				delete(hero.Skills, k)
			}
		}
		hero.Skills[a.Slot] = a.Upgrade.Ability
	case "toggle":
		if !slices.Contains(all, a.Upgrade.Ability) || !slices.Contains(config.UpgradeRarities[:], a.Upgrade.Rarity) {
			return invalid
		}
		if hero.Upgrades[a.Upgrade] {
			delete(hero.Upgrades, a.Upgrade)
		} else {
			hero.Upgrades[a.Upgrade] = true
		}
	case "base", "max":
		clear(hero.Upgrades)
		if a.Command == "max" {
			for _, id := range all {
				for _, rar := range config.UpgradeRarities {
					hero.Upgrades[p.Upgrade{Ability: id, Rarity: rar}] = true
				}
			}
		}
	case "health", "ordinary", "heavy":
		if a.Choice != 1 && a.Choice != -1 {
			return invalid
		}
		r := &hero.Resources
		switch a.Command {
		case "health":
			r.MaxHP = min(999, max(1, r.MaxHP+float32(a.Choice*10)))
			r.HP = r.MaxHP
		case "ordinary":
			r.MaxOrdinary = min(99, max(0, r.MaxOrdinary+a.Choice))
			r.Ordinary = r.MaxOrdinary
		case "heavy":
			r.MaxHeavy = min(99, max(0, r.MaxHeavy+a.Choice))
			r.Heavy = r.MaxHeavy
		}
	case "drop":
		if a.Relic < p.Feather || a.Relic >= p.RelicCount || a.Choice < 1 || a.Choice > 3 {
			return invalid
		}
		t.Drop, t.Rank = a.Relic, uint8(a.Choice)
	case "equip":
		if a.Choice < 0 || a.Choice >= 3 {
			return invalid
		}
		r := &hero.Relics
		for i, k := range r.Slots {
			if k == t.Drop {
				r.Slots[i] = 0
			}
		}
		r.Slots[a.Choice] = t.Drop
		r.Best[t.Drop] = t.Rank
		r.Revision++
	default:
		return invalid
	}
	return nil
}

func (w *World) addTrainee(hero *Player, pos p.Vec2, dead bool) *Player {
	id := w.newID()
	class := p.Guardian
	for _, c := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
		used := false
		for _, a := range w.Players {
			if a.Class == c {
				used = true
			}
		}
		if !used {
			class = c
			break
		}
	}
	q := trainingCopy(hero)
	q.ID = id
	q.Name = fmt.Sprintf("Ally %d", id)
	q.Class = class
	q.awakening = p.Awakening{}
	q.Position = pos
	q.Dead = dead
	q.Resources = p.Resources{MaxHP: 100, HP: float32(20 + len(w.practice.allies)*20)}
	if dead {
		q.Resources.HP = 0
	}
	clear(q.Skills)
	clear(q.Upgrades)
	q.Relics = p.Relics{}
	q.deal = p.Deal{}
	w.Players[id] = q
	w.practice.allies[id] = true
	return q
}
func (w *World) trainingRoom(hero *Player, r *dungeon.Room) {
	t := w.practice
	if r.Combat() || r.Mimic || r.ID == "yard" || r.ID == "spring1" || r.ID == "spring2" {
		t.before = trainingCopy(hero)
		t.before.Cooldowns = maps.Clone(hero.Cooldowns)
		t.before.DashCooldown = hero.DashCooldown
		t.before.AttackCooldown = hero.AttackCooldown
		t.fallen = false
		for id := range t.allies {
			if w.Players[id].Dead {
				t.fallen = true
			}
		}
		if r.Combat() {
			w.rng = rand.New(rand.NewSource(w.seed))
		}
	}
	if r.ID == "yard" {
		for id := range t.allies {
			delete(w.Players, id)
			delete(t.allies, id)
		}
		c := r.Bounds.Center()
		for _, v := range []p.Vec2{{X: -6}, {X: 3}, {X: 5}, {X: 4, Y: -2}} {
			e := w.spawnEnemy(r, dungeon.Spawn{Kind: p.SkeletonWarrior, Position: c.Add(v)})
			e.HP = 10000
			e.MaxHP = e.HP
		}
		for _, x := range []float32{-2, 2} {
			w.addTrainee(hero, c.Add(p.Vec2{X: x, Y: 4}), false)
		}
	}
	if r.ID == "king" && t.Boss != 0 {
		hero.Position = r.Bounds.Center().Add(p.Vec2{X: 2, Y: -1})
	}
}
func (w *World) leaveYard() {
	t := w.practice
	for id, hero := range w.Players {
		if t.allies[id] {
			continue
		}
		if hero.RoomID != "yard" {
			if len(t.allies) > 0 && w.Dungeon.Room("yard").Visited {
				hero.passive = passiveCombat{}
				w.Dungeon.Room("yard").Visited = false
			}
			for key, e := range w.Enemies {
				if e.RoomID == "yard" {
					delete(w.Enemies, key)
				}
			}
			for key := range t.allies {
				q := w.Players[key]
				if !q.Dead && hero.RoomID != q.RoomID {
					delete(w.Players, key)
					delete(t.allies, key)
				}
			}
		}
	}
}
