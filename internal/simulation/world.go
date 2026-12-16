package simulation

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"

	"dungeonforge/internal/ai"
	"dungeonforge/internal/classes"
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
)

type Player struct {
	ID                      protocol.EntityID
	Name                    string
	Class                   protocol.ClassID
	Position, Velocity, Aim protocol.Vec2
	RoomID                  protocol.RoomID
	Resources               protocol.Resources
	Level                   int
	Dead                    bool
	Cooldowns               map[protocol.AbilitySlot]float32
	AttackCooldown          float32
	AttackPending           bool
	AttackHitDone           bool
	AttackStateLeft         float32
	AttackDuration          float32
	AttackDamage            float32
	AttackAim               protocol.Vec2
	DashCooldown            float32
	ShieldUntil             float32
	DamageBuffUntil         float32
	SlowUntil               float32
	RootedUntil             float32
	StunnedUntil            float32
	ControlImmuneUntil      float32
	InvulnerableUntil       float32
	RUnlocked               bool
	RPower                  int
	PendingUpgrade          bool
	FountainUsed            bool
	Input                   protocol.Input
	InputAge                float32
	LastActionSequence      uint32
	WasControlled           bool
}

type Enemy struct {
	ID                        protocol.EntityID
	RoomID                    protocol.RoomID
	Kind                      protocol.EnemyKind
	Position, Velocity, Aim   protocol.Vec2
	HP, MaxHP, Damage, Radius float32
	State                     string
	StateLeft                 float32
	TargetID                  protocol.EntityID
	Dead                      bool
	Elite                     bool
	SlowUntil                 float32
	Brain                     *ai.ArcherBrain
	Threat                    map[protocol.EntityID]float32
	TargetCooldown            float32
	AttackCooldown            float32
	AttackPending             bool
	AttackHitDone             bool
	AttackDuration            float32
	DodgeCooldown             float32
	StunCooldown              float32
	AttackStuns               bool
	StrikeDirection           protocol.Vec2
	LungeReadyAt              float32
	EscapeGoal                protocol.Vec2
	EscapeUntil               float32
	NextEscapeCheck           float32
	HealCooldown              float32
	HealCharges               int
	HealTargetID              protocol.EntityID
}

type Projectile struct {
	ID                   protocol.EntityID
	Kind                 protocol.ProjectileKind
	OwnerID              protocol.EntityID
	Hostile              bool
	Position, Velocity   protocol.Vec2
	SpawnPosition        protocol.Vec2
	Height               float32
	NetFlight            float32
	Radius, Life, Damage float32
}

type Trap struct {
	ID, OwnerID   protocol.EntityID
	Position      protocol.Vec2
	Hostile       bool
	Triggered     bool
	ArmTime, Life float32
}

type savedPlayer struct {
	Class          protocol.ClassID
	Resources      protocol.Resources
	Level          int
	RUnlocked      bool
	RPower         int
	FountainUsed   bool
	PendingUpgrade bool
}

type World struct {
	Tick        uint64
	Time        float32
	Dungeon     *dungeon.Dungeon
	Players     map[protocol.EntityID]*Player
	Enemies     map[protocol.EntityID]*Enemy
	Projectiles map[protocol.EntityID]*Projectile
	Traps       map[protocol.EntityID]*Trap
	DashEffects []protocol.DashEffect
	HitEffects  []protocol.HitEffect
	Victory     bool
	Checkpoint  protocol.Vec2

	rng    *rand.Rand
	seed   int64
	nextID protocol.EntityID
	events []protocol.Event
	saved  map[string]savedPlayer
}

func NewWorld(seed int64) *World {
	if seed == 0 {
		seed = 1
	}
	d := dungeon.Standard()
	return &World{
		Dungeon: d, Players: make(map[protocol.EntityID]*Player), Enemies: make(map[protocol.EntityID]*Enemy),
		Projectiles: make(map[protocol.EntityID]*Projectile), Traps: make(map[protocol.EntityID]*Trap),
		rng: rand.New(rand.NewSource(seed)), seed: seed, nextID: 100, Checkpoint: d.Start, saved: make(map[string]savedPlayer),
	}
}

func (w *World) Seed() int64 { return w.seed }

func (w *World) newID() protocol.EntityID { w.nextID++; return w.nextID }

func validName(name string) bool {
	name = strings.TrimSpace(name)
	return name != "" && len(name) <= 24
}

func (w *World) AddPlayer(id protocol.EntityID, name string, classID protocol.ClassID) error {
	if len(w.Players) >= 4 {
		return fmt.Errorf("server is full (4 players)")
	}
	if !validName(name) {
		return fmt.Errorf("name must contain 1-24 bytes")
	}
	name = strings.TrimSpace(name)
	for _, p := range w.Players {
		if strings.EqualFold(p.Name, name) {
			return fmt.Errorf("name is already in use")
		}
	}
	definition, err := classes.Definition(classID)
	if err != nil {
		return err
	}
	p := &Player{
		ID: id, Name: name, Class: classID, Position: w.Checkpoint, Aim: protocol.Vec2{Y: 1}, RoomID: w.Dungeon.FindRoom(w.Checkpoint), Level: 1,
		Resources: protocol.Resources{HP: definition.MaxHP, MaxHP: definition.MaxHP, Mana: definition.MaxMana, MaxMana: definition.MaxMana,
			Ordinary: definition.Ordinary, MaxOrdinary: definition.Ordinary, Heavy: definition.Heavy, MaxHeavy: definition.Heavy},
		Cooldowns: make(map[protocol.AbilitySlot]float32),
	}
	index := len(w.Players)
	offsets := []protocol.Vec2{{X: -1.5}, {X: 1.5}, {Y: -1.5}, {Y: 1.5}}
	candidate := p.Position.Add(offsets[index])
	if w.Dungeon.CanOccupy(candidate, config.PlayerRadius) {
		p.Position = candidate
		p.RoomID = w.Dungeon.FindRoom(candidate)
	}
	if saved, ok := w.saved[name]; ok && saved.Class == classID {
		p.Resources = saved.Resources
		p.Level = saved.Level
		p.RUnlocked = saved.RUnlocked
		p.RPower = saved.RPower
		p.FountainUsed = saved.FountainUsed
		p.PendingUpgrade = saved.PendingUpgrade
		if p.Resources.HP <= 0 {
			p.Resources.HP = 1
		}
	}
	w.Players[id] = p
	w.emit(protocol.Event{Kind: protocol.EventInfo, Text: fmt.Sprintf("%s joined as %s", name, definition.Name), PlayerID: id})
	return nil
}

func (w *World) RemovePlayer(id protocol.EntityID) {
	p, ok := w.Players[id]
	if !ok {
		return
	}
	w.saved[p.Name] = savedPlayer{Class: p.Class, Resources: p.Resources, Level: p.Level, RUnlocked: p.RUnlocked, RPower: p.RPower, FountainUsed: p.FountainUsed, PendingUpgrade: p.PendingUpgrade}
	delete(w.Players, id)
	w.emit(protocol.Event{Kind: protocol.EventInfo, Text: fmt.Sprintf("%s left", p.Name), PlayerID: id})
	if len(w.Players) == 0 {
		for _, room := range w.Dungeon.Rooms {
			if room.State == dungeon.RoomActive {
				w.resetRoom(room)
			}
		}
		w.Projectiles = make(map[protocol.EntityID]*Projectile)
		w.Traps = make(map[protocol.EntityID]*Trap)
	}
}

func (w *World) ApplyInput(id protocol.EntityID, input protocol.Input) error {
	p, ok := w.Players[id]
	if !ok {
		return fmt.Errorf("unknown player")
	}
	if input.Sequence <= p.Input.Sequence {
		return fmt.Errorf("stale input")
	}
	if !finite(input.Move) || !finite(input.Aim) {
		return fmt.Errorf("non-finite input")
	}
	if input.Move.Length() > 1 {
		input.Move = input.Move.Normalize()
	}
	if input.Aim.Length() > 0 {
		input.Aim = input.Aim.Normalize()
	} else {
		input.Aim = p.Aim
	}
	p.Input = input
	p.InputAge = 0
	return nil
}

func finite(v protocol.Vec2) bool {
	return !math.IsNaN(float64(v.X)) && !math.IsNaN(float64(v.Y)) && !math.IsInf(float64(v.X), 0) && !math.IsInf(float64(v.Y), 0)
}

func (w *World) emit(event protocol.Event)     { event.Tick = w.Tick; w.events = append(w.events, event) }
func (w *World) DrainEvents() []protocol.Event { events := w.events; w.events = nil; return events }

func (w *World) Step(dt float32) {
	if dt <= 0 || dt > .1 {
		dt = config.FixedDelta
	}
	w.Tick++
	w.Time = float32(w.Tick) * config.FixedDelta
	w.updateDashEffects()
	w.updateHitEffects()
	w.updatePlayers(dt)
	w.updateRoomActivation()
	w.updateEnemies(dt)
	w.resolveEnemyCollisions()
	w.updateProjectiles(dt)
	w.updateTraps(dt)
	w.checkCombatEnd()
	w.checkGroupWipe()
}

func (w *World) updatePlayers(dt float32) {
	for _, p := range w.Players {
		if p.AttackCooldown > 0 {
			p.AttackCooldown -= dt
		}
		if p.DashCooldown > 0 {
			p.DashCooldown -= dt
		}
		for slot, cooldown := range p.Cooldowns {
			cooldown -= dt
			if cooldown <= 0 {
				delete(p.Cooldowns, slot)
			} else {
				p.Cooldowns[slot] = cooldown
			}
		}
		if p.Dead {
			p.AttackPending = false
			p.Velocity = protocol.Vec2{}
			continue
		}
		definition := config.Classes[p.Class]
		p.Resources.Mana = min32(p.Resources.MaxMana, p.Resources.Mana+definition.ManaRegen*dt)
		if p.Input.Aim != (protocol.Vec2{}) {
			p.Aim = p.Input.Aim
		}
		w.updatePlayerAttack(p, dt)
		p.InputAge += dt
		controlled := p.SlowUntil > w.Time || p.RootedUntil > w.Time || p.StunnedUntil > w.Time
		if p.WasControlled && !controlled {
			p.ControlImmuneUntil = w.Time + 2
		}
		p.WasControlled = controlled
		move := protocol.Vec2{}
		if p.InputAge <= config.InputTimeout && p.RootedUntil <= w.Time && p.StunnedUntil <= w.Time {
			move = p.Input.Move
		}
		speed := config.PlayerSpeed
		if p.SlowUntil > w.Time {
			speed *= .45
		}
		p.Velocity = move.Mul(speed)
		before := p.Position
		p.Position = w.Dungeon.Move(p.Position, p.Velocity.Mul(dt), config.PlayerRadius)
		if dt > 0 {
			p.Velocity = p.Position.Sub(before).Mul(1 / dt)
		}
		p.RoomID = w.Dungeon.FindRoom(p.Position)
	}
}

func (w *World) updateRoomActivation() {
	if w.Victory {
		return
	}
	for _, room := range w.Dungeon.Rooms {
		if room.State != dungeon.RoomIdle {
			continue
		}
		allInside := true
		living := 0
		for _, p := range w.Players {
			if p.Dead {
				continue
			}
			living++
			if p.RoomID != room.ID || !w.playerClearOfDoors(p, room) {
				allInside = false
				break
			}
		}
		if living > 0 && allInside {
			w.startRoom(room)
			return
		}
	}
}

func (w *World) playerClearOfDoors(player *Player, room *dungeon.Room) bool {
	const clearance = float32(1.0)
	for _, id := range room.DoorIDs {
		door := w.Dungeon.Doors[id]
		if math.Abs(float64(player.Position.X-door.Position.X)) <= float64(door.Width/2+config.PlayerRadius) && math.Abs(float64(player.Position.Y-door.Position.Y)) < float64(clearance) {
			return false
		}
	}
	return true
}

func (w *World) startRoom(room *dungeon.Room) {
	room.State = dungeon.RoomActive
	w.Dungeon.SetRoomDoors(room, true)
	for _, spawn := range room.Spawns {
		definition := config.Monsters[spawn.Kind]
		multiplier := float32(1)
		if spawn.Elite {
			multiplier = 1.6
		}
		e := &Enemy{ID: w.newID(), RoomID: room.ID, Kind: spawn.Kind, Position: spawn.Position, Aim: protocol.Vec2{Y: -1}, HP: definition.MaxHP * multiplier, MaxHP: definition.MaxHP * multiplier,
			Damage: definition.Damage, Radius: definition.Radius, Elite: spawn.Elite, Threat: make(map[protocol.EntityID]float32), State: string(ai.SelectTarget)}
		if spawn.Elite {
			e.Damage *= 1.35
		}
		if spawn.Kind == protocol.SkeletonArcher {
			e.Brain = ai.NewArcherBrain(w.seed + int64(e.ID)*7919)
		}
		if spawn.Kind == protocol.SkeletonCleric {
			e.HealCharges = 3
			e.HealCooldown = 1.5
		}
		w.Enemies[e.ID] = e
	}
	w.emit(protocol.Event{Kind: protocol.EventCombatStart, RoomID: room.ID, Text: "Combat started: " + room.Name})
}

func (w *World) resetRoom(room *dungeon.Room) {
	for id, e := range w.Enemies {
		if e.RoomID == room.ID {
			delete(w.Enemies, id)
		}
	}
	room.State = dungeon.RoomIdle
	w.Dungeon.SetRoomDoors(room, false)
	if len(room.DoorIDs) > 1 {
		w.Dungeon.Doors[room.DoorIDs[len(room.DoorIDs)-1]].Closed = true
	}
	for id, t := range w.Traps {
		if t.Hostile && w.Dungeon.FindRoom(t.Position) == room.ID {
			delete(w.Traps, id)
		}
	}
}

func (w *World) checkCombatEnd() {
	for _, room := range w.Dungeon.Rooms {
		if room.State != dungeon.RoomActive {
			continue
		}
		alive := 0
		for _, e := range w.Enemies {
			if e.RoomID == room.ID && !e.Dead {
				alive++
			}
		}
		if alive > 0 {
			continue
		}
		room.State = dungeon.RoomCleared
		w.Dungeon.SetRoomDoors(room, false)
		for _, p := range w.Players {
			p.Resources.Ordinary = p.Resources.MaxOrdinary
		}
		for id, p := range w.Projectiles {
			if p.Hostile {
				delete(w.Projectiles, id)
			}
		}
		for id, t := range w.Traps {
			if t.Hostile {
				delete(w.Traps, id)
			}
		}
		w.emit(protocol.Event{Kind: protocol.EventCombatEnd, RoomID: room.ID, Text: "Room cleared. Cleric ordinary cells restored; health and mana were not restored."})
		if room.Final {
			w.Victory = true
			w.emit(protocol.Event{Kind: protocol.EventVictory, RoomID: room.ID, Text: "Dungeon completed — the party is victorious!"})
		}
	}
}

func (w *World) checkGroupWipe() {
	if len(w.Players) == 0 {
		return
	}
	for _, p := range w.Players {
		if !p.Dead {
			return
		}
	}
	for _, room := range w.Dungeon.Rooms {
		if room.State == dungeon.RoomActive {
			w.resetRoom(room)
		}
	}
	w.Projectiles = make(map[protocol.EntityID]*Projectile)
	w.Traps = make(map[protocol.EntityID]*Trap)
	for _, p := range w.Players {
		p.Position = w.Checkpoint
		p.RoomID = w.Dungeon.FindRoom(w.Checkpoint)
		p.Dead = false
		p.Resources.HP = p.Resources.MaxHP
		p.Resources.Mana = p.Resources.MaxMana
		p.Resources.Ordinary = p.Resources.MaxOrdinary
		p.Resources.Heavy = p.Resources.MaxHeavy
		p.Cooldowns = make(map[protocol.AbilitySlot]float32)
		p.SlowUntil = 0
		p.RootedUntil = 0
		p.StunnedUntil = 0
		p.ShieldUntil = 0
		p.DamageBuffUntil = 0
		p.InvulnerableUntil = 0
		p.Input = protocol.Input{}
		w.emit(protocol.Event{Kind: protocol.EventRespawn, PlayerID: p.ID, TargetID: p.ID, Text: p.Name + " respawned at the checkpoint with full resources"})
	}
}

func (w *World) ActivateFountain(id protocol.EntityID) error {
	p, ok := w.Players[id]
	if !ok || p.Dead {
		return fmt.Errorf("only a living player can use the fountain")
	}
	if p.FountainUsed {
		return fmt.Errorf("this player has already used the fountain")
	}
	for i := range w.Dungeon.Fountains {
		f := &w.Dungeon.Fountains[i]
		if p.Position.Distance(f.Position) > config.InteractionRange {
			continue
		}
		p.Resources.HP = p.Resources.MaxHP
		p.Resources.Mana = p.Resources.MaxMana
		p.Resources.Ordinary = p.Resources.MaxOrdinary
		p.Resources.Heavy = p.Resources.MaxHeavy
		p.Level++
		p.FountainUsed = true
		p.PendingUpgrade = true
		w.Checkpoint = f.Position.Add(protocol.Vec2{Y: 2})
		f.Active = true
		w.emit(protocol.Event{Kind: protocol.EventFountain, PlayerID: id, Text: p.Name + " activated the fountain: level gained and resources restored"})
		resource := "ordinary cell"
		if p.Class != protocol.Cleric {
			resource = "maximum mana"
		}
		w.emit(protocol.Event{Kind: protocol.EventUpgradeOffer, PlayerID: id, TargetID: id, Text: fmt.Sprintf("Choose an upgrade: 1 health, 2 %s, 3 unlock/improve R", resource)})
		return nil
	}
	return fmt.Errorf("move closer to the fountain")
}

func (w *World) ChooseUpgrade(id protocol.EntityID, choice int) error {
	p, ok := w.Players[id]
	if !ok || !p.PendingUpgrade {
		return fmt.Errorf("no upgrade is pending")
	}
	switch choice {
	case 1:
		p.Resources.MaxHP += 25
	case 2:
		if p.Class != protocol.Cleric {
			p.Resources.MaxMana += 20
			p.Resources.Mana = min32(p.Resources.MaxMana, p.Resources.Mana+20)
		} else {
			p.Resources.MaxOrdinary++
			p.Resources.Ordinary++
		}
	case 3:
		if !p.RUnlocked {
			p.RUnlocked = true
		} else {
			p.RPower++
		}
	default:
		return fmt.Errorf("upgrade choice must be 1, 2 or 3")
	}
	p.PendingUpgrade = false
	w.emit(protocol.Event{Kind: protocol.EventInfo, PlayerID: id, Text: p.Name + " selected an upgrade"})
	return nil
}

func min32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}
func max32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func (w *World) sortedPlayers() []*Player {
	out := make([]*Player, 0, len(w.Players))
	for _, p := range w.Players {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (w *World) Snapshot() protocol.Snapshot {
	s := protocol.Snapshot{Tick: w.Tick, Victory: w.Victory, Dashes: append([]protocol.DashEffect(nil), w.DashEffects...), Hits: append([]protocol.HitEffect(nil), w.HitEffects...)}
	for _, p := range w.sortedPlayers() {
		s.Players = append(s.Players, playerState(p))
	}
	enemies := make([]*Enemy, 0, len(w.Enemies))
	for _, e := range w.Enemies {
		enemies = append(enemies, e)
	}
	sort.Slice(enemies, func(i, j int) bool { return enemies[i].ID < enemies[j].ID })
	for _, e := range enemies {
		var left float32
		if e.State == "lunge" && !e.AttackHitDone && !e.Dead {
			left = max(0, e.StateLeft-(config.LungeDuration-config.LungeImpact))
		}
		s.Enemies = append(s.Enemies, protocol.EnemyState{LungeLeft: left, ID: e.ID, RoomID: e.RoomID, Kind: e.Kind, Position: e.Position, Velocity: e.Velocity, Aim: e.Aim, HP: e.HP, MaxHP: e.MaxHP, State: e.State, TargetID: e.TargetID, HealTargetID: e.HealTargetID, Dead: e.Dead, SlowUntil: e.SlowUntil})
	}
	for _, p := range w.Projectiles {
		s.Projectiles = append(s.Projectiles, protocol.ProjectileState{ID: p.ID, Kind: p.Kind, OwnerID: p.OwnerID, Hostile: p.Hostile, Position: p.Position, Velocity: p.Velocity, SpawnPosition: p.SpawnPosition, Height: p.Height, Radius: p.Radius, Life: p.Life})
	}
	for _, t := range w.Traps {
		s.Traps = append(s.Traps, protocol.TrapState{ID: t.ID, OwnerID: t.OwnerID, Position: t.Position, Hostile: t.Hostile, Armed: t.ArmTime <= 0, Triggered: t.Triggered, ArmTime: t.ArmTime, Life: t.Life})
	}
	for _, room := range w.Dungeon.Rooms {
		left := 0
		for _, e := range w.Enemies {
			if e.RoomID == room.ID && !e.Dead {
				left++
			}
		}
		s.Rooms = append(s.Rooms, protocol.RoomState{ID: room.ID, Name: room.Name, State: room.State, EnemiesLeft: left})
		for _, id := range room.DoorIDs {
			door := w.Dungeon.Doors[id]
			s.Doors = append(s.Doors, protocol.DoorState{ID: door.ID, Position: door.Position, Width: door.Width, Closed: door.Closed})
		}
	}
	for _, f := range w.Dungeon.Fountains {
		s.Fountains = append(s.Fountains, protocol.FountainState{ID: f.ID, Position: f.Position, Active: f.Active})
	}
	return s
}

func playerState(p *Player) protocol.PlayerState {
	cooldowns := make(map[protocol.AbilitySlot]float32, len(p.Cooldowns))
	for slot, value := range p.Cooldowns {
		cooldowns[slot] = value
	}
	return protocol.PlayerState{ID: p.ID, Name: p.Name, Class: p.Class, Position: p.Position, Velocity: p.Velocity, Aim: p.Aim, RoomID: p.RoomID, Resources: p.Resources, Level: p.Level, Dead: p.Dead, Cooldowns: cooldowns,
		AttackCooldown: p.AttackCooldown, AttackPending: p.AttackPending, AttackStateLeft: p.AttackStateLeft, AttackDuration: p.AttackDuration, DashCooldown: p.DashCooldown, ShieldUntil: p.ShieldUntil, DamageBuffUntil: p.DamageBuffUntil, SlowUntil: p.SlowUntil, RootedUntil: p.RootedUntil, StunnedUntil: p.StunnedUntil, ControlImmuneUntil: p.ControlImmuneUntil, InvulnerableUntil: p.InvulnerableUntil,
		RUnlocked: p.RUnlocked, RPower: p.RPower, PendingUpgrade: p.PendingUpgrade, FountainUsed: p.FountainUsed}
}

func (w *World) damagePlayer(p *Player, damage float32) {
	if p.Dead || p.InvulnerableUntil > w.Time {
		return
	}
	if p.ShieldUntil > w.Time {
		damage *= .4
	}
	before := p.Resources.HP
	p.Resources.HP = max32(0, p.Resources.HP-damage)
	w.recordHit(p.ID, p.Position, before-p.Resources.HP)
	if p.Resources.HP == 0 {
		p.Dead = true
		p.Velocity = protocol.Vec2{}
		w.emit(protocol.Event{Kind: protocol.EventDeath, PlayerID: p.ID, Text: p.Name + " died"})
	}
}

func (w *World) damageEnemy(e *Enemy, damage float32, source protocol.EntityID) {
	if e.Dead {
		return
	}
	before := e.HP
	e.HP = max32(0, e.HP-damage)
	w.recordHit(e.ID, e.Position, before-e.HP)
	e.Threat[source] += damage
	if e.HP == 0 {
		e.Dead = true
		e.Velocity = protocol.Vec2{}
		if e.Brain != nil {
			e.Brain.Kill()
		}
		e.State = string(ai.Dead)
	}
}

func (w *World) applySlowToPlayer(p *Player, duration float32, rooted bool) {
	if p.ControlImmuneUntil > w.Time {
		return
	}
	if rooted {
		p.RootedUntil = w.Time + duration
	} else {
		p.SlowUntil = w.Time + duration
	}
}

func (w *World) reject(id protocol.EntityID, err error) {
	w.emit(protocol.Event{Kind: protocol.EventRejected, PlayerID: id, TargetID: id, Text: err.Error()})
}
