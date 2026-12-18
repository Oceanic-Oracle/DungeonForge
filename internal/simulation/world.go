package simulation

import (
	"fmt"
	"maps"
	"math"
	"math/rand"
	"slices"
	"sort"
	"strings"

	"dungeonforge/internal/ai"
	"dungeonforge/internal/classes"
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
)

type Player struct {
	ID                       protocol.EntityID
	Name                     string
	Class                    protocol.ClassID
	Position, Velocity, Aim  protocol.Vec2
	RoomID                   protocol.RoomID
	Resources                protocol.Resources
	Level                    int
	Dead                     bool
	Cooldowns                map[protocol.SkillID]float32
	AttackCooldown           float32
	AttackPending            bool
	AttackHitDone            bool
	AttackStateLeft          float32
	AttackDuration           float32
	AttackDamage             float32
	AttackAim                protocol.Vec2
	DashCooldown             float32
	ShieldUntil              float32
	AvatarUntil, HasteUntil  float32
	AvatarExtensions         int
	TemporaryHP, AttackRange float32
	LastTarget, Owner        protocol.EntityID
	ShotDamage               float32
	Expires, Side            float32
	SlowUntil                float32
	RootedUntil              float32
	StunnedUntil             float32
	ControlImmuneUntil       float32
	InvulnerableUntil        float32
	Upgrades                 protocol.Upgrades
	BasicProgress            protocol.BasicProgress
	EmpoweredArrow, Decoy    bool
	Skills                   map[protocol.AbilitySlot]protocol.SkillID
	Used                     map[string]bool
	Offer                    protocol.Offer
	RewardHistory            []protocol.Reward
	Input                    protocol.Input
	InputAge                 float32
	LastActionSequence       uint32
	WasControlled            bool
}

type Enemy struct {
	RootUntil, TauntUntil     float32
	BurnUntil                 float32
	NextBurn                  uint64
	BurnRemaining             int
	Burner, Taunter           protocol.EntityID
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
	BurnCount                                int
	SlowDuration, SplashDamage, SplashRadius float32
	ID                                       protocol.EntityID
	Kind                                     protocol.ProjectileKind
	OwnerID                                  protocol.EntityID
	Hostile                                  bool
	Position, Velocity                       protocol.Vec2
	SpawnPosition                            protocol.Vec2
	Height                                   float32
	NetFlight                                float32
	BasicBolt, Pierce                        bool
	FirstHit                                 *Enemy
	Radius, Life, Damage                     float32
}

type Trap struct {
	Radius, RootDuration, SlowDuration float32
	RootAll                            bool
	ID, OwnerID                        protocol.EntityID
	Position                           protocol.Vec2
	Hostile                            bool
	Triggered                          bool
	ArmTime, Life                      float32
}

type World struct {
	Defeat      bool
	Ghosts      map[protocol.EntityID]*Player
	Areas       []zone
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
	saved  map[string]*Player
}

func NewWorld(seed int64) *World {
	return newWorld(seed, dungeon.Standard())
}

func NewWorldWithLayout(seed int64, layout dungeon.Layout) (*World, error) {
	d, err := layout.NewDungeon()
	if err != nil {
		return nil, err
	}
	return newWorld(seed, d), nil
}

func newWorld(seed int64, d *dungeon.Dungeon) *World {
	if seed == 0 {
		seed = 1
	}
	return &World{
		Ghosts: make(map[protocol.EntityID]*Player), Dungeon: d, Players: make(map[protocol.EntityID]*Player), Enemies: make(map[protocol.EntityID]*Enemy),
		Projectiles: make(map[protocol.EntityID]*Projectile), Traps: make(map[protocol.EntityID]*Trap),
		rng: rand.New(rand.NewSource(seed)), seed: seed, nextID: 100, Checkpoint: d.Start, saved: make(map[string]*Player),
	}
}

func (w *World) Seed() int64 { return w.seed }

func (w *World) newID() protocol.EntityID { w.nextID++; return w.nextID }

func validName(name string) bool {
	name = strings.TrimSpace(name)
	return name != "" && len(name) <= 24
}

func (w *World) AddPlayer(id protocol.EntityID, name string, classID protocol.ClassID) error {
	if len(w.Players) >= protocol.MaxParty {
		return fmt.Errorf("server is full (3 players)")
	}
	if !validName(name) {
		return fmt.Errorf("name must contain 1-24 bytes")
	}
	name = strings.TrimSpace(name)
	for _, p := range w.Players {
		if p.Class == classID {
			return fmt.Errorf("Class taken")
		}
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
		Upgrades: make(protocol.Upgrades), Skills: make(map[protocol.AbilitySlot]protocol.SkillID), Used: make(map[string]bool), Cooldowns: make(map[protocol.SkillID]float32),
	}
	index := len(w.Players)
	offsets := []protocol.Vec2{{X: -1.5}, {X: 1.5}, {Y: -1.5}, {Y: 1.5}}
	candidate := p.Position.Add(offsets[index])
	if w.Dungeon.CanOccupy(candidate, config.PlayerRadius) {
		p.Position = candidate
		p.RoomID = w.Dungeon.FindRoom(candidate)
	}
	if saved, ok := w.saved[name]; ok && saved.Class == classID {
		p = saved
		// Rejoin a fight that started while the client was away.
		for _, ally := range w.sortedPlayers() {
			if room := w.Dungeon.Room(ally.RoomID); !p.Dead && !ally.Dead && room != nil && room.State == dungeon.RoomActive && p.RoomID != room.ID {
				p.Position, p.RoomID = ally.Position, ally.RoomID
				break
			}
		}
		oldID := p.ID
		for _, g := range w.Ghosts {
			if g.Owner == oldID && g.Decoy {
				g.Owner = id
			}
		}
		for i := range w.Areas {
			if w.Areas[i].owner == oldID {
				w.Areas[i].owner = id
			}
		}
		for _, shot := range w.Projectiles {
			if !shot.Hostile && shot.OwnerID == oldID {
				shot.OwnerID = id
			}
		}
		for _, trap := range w.Traps {
			if trap.OwnerID == oldID {
				trap.OwnerID = id
			}
		}
		for _, enemy := range w.Enemies {
			if enemy.Burner == oldID {
				enemy.Burner = id
			}
			if enemy.Taunter == oldID {
				enemy.Taunter = id
			}
		}
		p.ID = id
		p.LastActionSequence = 0
		p.Input = protocol.Input{}
		delete(w.saved, name)
	}
	w.Players[id] = p
	w.syncRewardLocks()
	w.emit(protocol.Event{Kind: protocol.EventInfo, Text: fmt.Sprintf("%s joined as %s", name, definition.Name), PlayerID: id})
	return nil
}

func (w *World) RemovePlayer(id protocol.EntityID) {
	p, ok := w.Players[id]
	if !ok {
		return
	}
	w.saved[p.Name] = p
	for key, g := range w.Ghosts {
		if g.Owner == id && !g.Decoy {
			delete(w.Ghosts, key)
		}
	}
	delete(w.Players, id)
	w.syncRewardLocks()
	w.emit(protocol.Event{Kind: protocol.EventInfo, Text: fmt.Sprintf("%s left", p.Name), PlayerID: id})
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
	if w.Defeat || w.Victory {
		w.Tick++
		return
	}
	if dt <= 0 || dt > .1 {
		dt = config.FixedDelta
	}
	w.Tick++
	w.Time = float32(w.Tick) * config.FixedDelta
	w.updateDashEffects()
	w.updateHitEffects()
	w.updatePlayers(dt)
	w.updateRoomActivation()
	w.updateSkills(dt)
	w.updateEnemies(dt)
	w.resolveEnemyCollisions()
	w.updateProjectiles(dt)
	w.updateTraps(dt)
	// Resolve lethal hits from the whole tick before granting a room clear.
	w.checkGroupWipe()
	if !w.Defeat {
		w.checkCombatEnd()
	}
}

func (p *Player) tickSkills(dt float32) {
	for skill, remaining := range p.Cooldowns {
		remaining -= dt
		if remaining < .001 {
			delete(p.Cooldowns, skill)
		} else {
			p.Cooldowns[skill] = remaining
		}
	}
}

func (w *World) updatePlayers(dt float32) {
	for _, p := range w.saved {
		p.tickSkills(dt)
	}
	for _, p := range w.Players {
		if p.AttackCooldown > 0 {
			p.AttackCooldown -= dt
		}
		if p.DashCooldown > 0 {
			p.DashCooldown -= dt
		}
		p.tickSkills(dt)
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
		if p.HasteUntil > w.Time {
			speed *= 1.3
		}
		if p.SlowUntil > w.Time {
			speed *= .45
		}
		p.Velocity = move.Mul(speed)
		before := p.Position
		p.Position = w.moveHero(p.Position, p.Velocity.Mul(dt))
		if dt > 0 {
			p.Velocity = p.Position.Sub(before).Mul(1 / dt)
		}
		p.RoomID = w.Dungeon.FindRoom(p.Position)
	}
}

// Combat rooms in this dungeon are entered from the lower Y corridor.
func (w *World) moveHero(from, delta protocol.Vec2) protocol.Vec2 {
	pos := w.Dungeon.Move(from, delta, config.PlayerRadius)
	if door := w.Dungeon.RewardThreshold(pos); door != nil {
		pos.Y = door.Position.Y - dungeon.EntryClearance
		half := door.Width/2 - config.PlayerRadius
		pos.X = door.Position.X + min(half, max(-half, pos.X-door.Position.X))
		if !w.Dungeon.CanOccupy(pos, config.PlayerRadius) {
			pos.X = door.Position.X
		}
	}
	return pos
}

func (w *World) updateRoomActivation() {
	if w.Victory {
		return
	}
	players := w.sortedPlayers()
	for _, room := range w.Dungeon.Route() {
		if room.State == dungeon.RoomIdle {
			entry := w.Dungeon.CombatEntry(room)
			if entry == nil || entry.Blocked() {
				continue
			}
		} else if room.Visited {
			continue
		}
		for _, p := range players {
			if p.Dead || p.RoomID != room.ID || !w.clearOfDoors(p.Position, room) {
				continue
			}
			w.gatherParty(room, p)
			if !room.Visited && room.State == dungeon.RoomCleared {
				w.discoverFountain(room)
			}
			room.Visited = true
			if room.State == dungeon.RoomIdle {
				w.startRoom(room)
			}
			return
		}
	}
}

func (w *World) gatherParty(room *dungeon.Room, leader *Player) {
	players := w.sortedPlayers()
	for _, p := range players {
		if p.Dead || p == leader {
			continue
		}
		// Search outward from the entrant, keeping the doorway clear.
	placed:
		for ring := 1; ring <= 4; ring++ {
			for dx := -ring; dx <= ring; dx++ {
				for dy := ring; dy >= -ring; dy-- {
					if dx != -ring && dx != ring && dy != -ring && dy != ring {
						continue
					}
					pos := leader.Position.Add(protocol.Vec2{X: float32(dx) * 1.2, Y: float32(dy) * 1.2})
					if w.Dungeon.FindRoom(pos) != room.ID || !w.Dungeon.CanOccupy(pos, config.PlayerRadius) || !w.clearOfDoors(pos, room) {
						continue
					}
					free := true
					for _, other := range players {
						if other != p && !other.Dead && pos.Distance(other.Position) < 2*config.PlayerRadius {
							free = false
							break
						}
					}
					if free {
						p.Position = pos
						p.RoomID = room.ID
						p.Velocity = protocol.Vec2{}
						break placed
					}
				}
			}
		}
	}
}

func (w *World) clearOfDoors(pos protocol.Vec2, room *dungeon.Room) bool {
	const clearance = dungeon.EntryClearance
	for _, door := range w.Dungeon.RoomDoors(room) {
		if math.Abs(float64(pos.X-door.Position.X)) <= float64(door.Width/2+config.PlayerRadius) && math.Abs(float64(pos.Y-door.Position.Y)) < float64(clearance) {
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
		w.syncRewardLocks()
		for _, p := range w.Players {
			p.Resources.Ordinary = p.Resources.MaxOrdinary
		}
		for _, p := range w.saved {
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
		if room.Role == dungeon.RoleFinal {
			w.discoverFountain(room)
			w.Victory = true
			w.syncRewardLocks()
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
	w.Defeat = true
	w.emit(protocol.Event{Kind: protocol.EventDefeat, Text: "The entire party has fallen."})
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
	s := protocol.Snapshot{WaitingForReward: w.waitingForReward(), Tick: w.Tick, Defeat: w.Defeat, Victory: w.Victory, Dashes: append([]protocol.DashEffect(nil), w.DashEffects...), Hits: append([]protocol.HitEffect(nil), w.HitEffects...)}
	for _, g := range w.Ghosts {
		if !g.Dead {
			s.Ghosts = append(s.Ghosts, playerState(g))
		}
	}
	for _, a := range w.Areas {
		s.Areas = append(s.Areas, a.Area)
	}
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
		s.Enemies = append(s.Enemies, protocol.EnemyState{RootUntil: e.RootUntil, BurnUntil: e.BurnUntil, TauntUntil: e.TauntUntil, LungeLeft: left, ID: e.ID, RoomID: e.RoomID, Kind: e.Kind, Position: e.Position, Velocity: e.Velocity, Aim: e.Aim, HP: e.HP, MaxHP: e.MaxHP, State: e.State, TargetID: e.TargetID, HealTargetID: e.HealTargetID, Dead: e.Dead, SlowUntil: e.SlowUntil})
	}
	for _, p := range w.Projectiles {
		s.Projectiles = append(s.Projectiles, protocol.ProjectileState{ID: p.ID, Kind: p.Kind, OwnerID: p.OwnerID, Hostile: p.Hostile, Position: p.Position, Velocity: p.Velocity, SpawnPosition: p.SpawnPosition, Height: p.Height, Radius: p.Radius, Life: p.Life})
	}
	for _, t := range w.Traps {
		s.Traps = append(s.Traps, protocol.TrapState{Radius: t.Radius, ID: t.ID, OwnerID: t.OwnerID, Position: t.Position, Hostile: t.Hostile, Armed: t.ArmTime <= 0, Triggered: t.Triggered, ArmTime: t.ArmTime, Life: t.Life})
	}
	for _, room := range w.Dungeon.Route() {
		left := 0
		for _, e := range w.Enemies {
			if e.RoomID == room.ID && !e.Dead {
				left++
			}
		}
		s.Rooms = append(s.Rooms, protocol.RoomState{Visited: room.Visited, ID: room.ID, Name: room.Name, State: room.State, EnemiesLeft: left})
		for _, door := range w.Dungeon.RoomDoors(room) {
			s.Doors = append(s.Doors, protocol.DoorState{ID: door.ID, Position: door.Position, Width: door.Width, Closed: door.Blocked()})
		}
	}
	for _, f := range w.Dungeon.Fountains {
		s.Fountains = append(s.Fountains, protocol.FountainState{ID: f.ID, Position: f.Position, Active: f.Active})
	}
	return s
}

func playerState(p *Player) protocol.PlayerState {
	cooldowns := make(map[protocol.AbilitySlot]float32, len(p.Cooldowns))
	for slot, id := range p.Skills {
		if cd := p.Cooldowns[id]; cd > 0 {
			cooldowns[slot] = cd
		}
	}
	return protocol.PlayerState{ID: p.ID, Name: p.Name, Class: p.Class, Position: p.Position, Velocity: p.Velocity, Aim: p.Aim, RoomID: p.RoomID, Resources: p.Resources, Level: p.Level, Dead: p.Dead, Cooldowns: cooldowns,
		AttackCooldown: p.AttackCooldown, AttackPending: p.AttackPending, AttackStateLeft: p.AttackStateLeft, AttackDuration: p.AttackDuration, DashCooldown: p.DashCooldown, ShieldUntil: p.ShieldUntil, AvatarUntil: p.AvatarUntil, HasteUntil: p.HasteUntil, TemporaryHP: p.TemporaryHP, SlowUntil: p.SlowUntil, RootedUntil: p.RootedUntil, StunnedUntil: p.StunnedUntil, ControlImmuneUntil: p.ControlImmuneUntil, InvulnerableUntil: p.InvulnerableUntil,
		BasicProgress: p.BasicProgress, Upgrades: maps.Clone(p.Upgrades), EmpoweredArrow: p.EmpoweredArrow, Decoy: p.Decoy, Skills: maps.Clone(p.Skills), Used: maps.Clone(p.Used), Offer: p.Offer, RewardHistory: slices.Clone(p.RewardHistory)}
}

func (w *World) damagePlayer(p *Player, damage float32) {
	if p.Dead || p.InvulnerableUntil > w.Time {
		return
	}
	if p.ShieldUntil > w.Time {
		damage *= .4
	}
	if w.sanctified(p) {
		damage *= .65
	}
	if p.AvatarUntil > w.Time {
		absorb := min(p.TemporaryHP, damage)
		p.TemporaryHP -= absorb
		damage -= absorb
	}
	before := p.Resources.HP
	p.Resources.HP = max32(0, p.Resources.HP-damage)
	w.recordHit(p.ID, p.Position, before-p.Resources.HP)
	if p.Resources.HP == 0 {
		p.Dead = true
		w.syncRewardLocks()
		p.Velocity = protocol.Vec2{}
		if p.Owner != 0 {
			delete(w.Ghosts, p.ID)
			return
		}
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
	if e.Threat == nil {
		e.Threat = make(map[protocol.EntityID]float32)
	}
	e.Threat[source] += damage
	if p := w.Players[source]; p != nil {
		p.LastTarget = e.ID
	}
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
	if w.immune(p) {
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
