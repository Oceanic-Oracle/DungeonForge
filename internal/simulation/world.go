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
	portalTick   uint64
	stats        protocol.HeroStats
	shieldCaster *Player
	shieldSkill  protocol.SkillID
	// Personal campaign progression persists on the saved hero across reconnects.
	springExhausted                           bool
	swordStep                                 uint8
	swordDeadline                             uint64
	passive                                   passiveCombat
	awakening                                 protocol.Awakening
	Relics                                    protocol.Relics
	pending                                   []protocol.RelicDrop
	chestEpoch                                uint64
	chestRoom                                 protocol.RoomID
	runeUsed                                  bool
	rune                                      protocol.Rune
	deal                                      protocol.Deal
	fireReady                                 uint64
	ignitedUntil, nextIgnition, holyFireUntil uint64
	ID                                        protocol.EntityID
	Name                                      string
	Class                                     protocol.ClassID
	Position, Velocity, Aim                   protocol.Vec2
	RoomID                                    protocol.RoomID
	Resources                                 protocol.Resources
	Level                                     int
	Dead                                      bool
	Cooldowns                                 map[protocol.SkillID]float32
	AttackCooldown                            float32
	AttackPending                             bool
	AttackHitDone                             bool
	AttackStateLeft                           float32
	AttackDuration                            float32
	AttackDamage                              float32
	AttackAim                                 protocol.Vec2
	DashCooldown                              float32
	ShieldUntil                               float32
	AvatarUntil, HasteUntil                   float32
	AvatarStart                               uint64
	AvatarExtensions                          int
	TemporaryHP, AttackRange                  float32
	sealUsed                                  bool
	spursUntil                                float32
	LastTarget, Owner                         protocol.EntityID
	ShotDamage                                float32
	Expires, Side                             float32
	SlowUntil                                 float32
	RootedUntil                               float32
	StunnedUntil                              float32
	ControlImmuneUntil                        float32
	InvulnerableUntil                         float32
	Upgrades                                  protocol.Upgrades
	BasicProgress                             protocol.BasicProgress
	EmpoweredArrow, Decoy                     bool
	Skills                                    map[protocol.AbilitySlot]protocol.SkillID
	Used                                      map[string]bool
	Offer                                     protocol.Offer
	RewardHistory                             []protocol.Reward
	Input                                     protocol.Input
	InputAge                                  float32
	LastActionSequence                        uint32
	conditions                                protocol.Conditions
	infectionDuration                         uint64
	fearOrigin                                protocol.Vec2
}

type Enemy struct {
	golemBreaks                      uint8
	golemMantleTick, golemBreastTick uint64
	golemHurt                        map[*Player]bool
	golemShard                       bool

	guardOpenUntil uint64 // an interrupt cannot shorten a frontal counter window
	guardWasBroken bool
	guardWear      float32 // resets only after an open stance
	spider         *caveSpider
	gargoyleFight
	boneShield                float32
	shieldUsed                bool
	raisedBy                  protocol.EntityID
	nextDrain                 uint64
	captive                   *Player
	former                    *Player // Stable identity across disconnect and reconnect.
	consumed                  bool
	knightHits                map[*Player]bool
	knightNextGuard           uint64
	spearHit                  map[*Player]bool
	spearLast                 string
	spearTarget               *Player
	spearRecoverTick          uint64
	spearMoveFrom             protocol.Vec2
	spearMoveTick             uint64
	spearFlankMate            protocol.EntityID
	spearFlankSide            float32
	coldHit                   map[*Player]bool
	trait                     protocol.Trait
	areas                     []protocol.TraitArea
	trailDistance             float32
	nextMark                  uint64
	markTarget                *Player
	markHit                   map[*Player]stormHits // Player identity survives reconnect.
	markWalk                  walkHistory
	ImpactTick, PhaseTick     uint64
	SwarmPoint                protocol.Vec2
	SwarmReadyTick            uint64
	retreatTarget             protocol.EntityID
	retreatTicks              int
	retreatTick               uint64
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
	healStartHP               float32 // Ordinary priest loses the channel when meaningfully wounded.
	HealCharges               int
	HealTargetID              protocol.EntityID
}

type Projectile struct {
	silkRoom                                 protocol.RoomID
	sickle                                   *sickleFlight
	summoner                                 *Player
	lichVolley                               uint64 // Lich fan cast tick, one contact per hero per fan
	guidedTarget                             *Player
	directBasic                              bool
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
	feather, fang, tip                       float32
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
	hasSpiderSilk       bool // Old encounters never scan shots for contact surfaces.
	portalReady         [4]uint64
	runStart            float32
	totals              protocol.RunStats
	lure                *protocol.Chest
	mimic               *Enemy
	campaignProgression bool
	practice            *trainingSession
	participants        map[*Player]bool
	runPlayed           map[*Player]bool
	completedClasses    map[*Player]bool
	combatClears        int
	chests              []protocol.Chest
	bloodRoom           protocol.RoomID

	// Optional local telemetry for melee and projectile hits, after mitigation.
	onEnemyHit    func(source protocol.EntityID, target protocol.EntityID, loss float32)
	king          *kingFight
	lich          *lichFight
	cryptKey      *protocol.CryptKeyState
	cryptPrepared bool // one-time solo campaign preparation at the crypt
	curse         protocol.Curse
	Defeat        bool
	Ghosts        map[protocol.EntityID]*Player
	Areas         []zone
	Tick          uint64
	Time          float32
	Dungeon       *dungeon.Dungeon
	Players       map[protocol.EntityID]*Player
	Enemies       map[protocol.EntityID]*Enemy
	Projectiles   map[protocol.EntityID]*Projectile
	Traps         map[protocol.EntityID]*Trap
	DashEffects   []protocol.DashEffect
	HitEffects    []protocol.HitEffect
	lightPulses   []protocol.LightPulse
	Victory       bool
	Checkpoint    protocol.Vec2

	wave            protocol.WaveState
	hordeParty      int
	roomParty       map[protocol.RoomID]int // initial expedition size at encounter entry
	expeditionParty int                     // occupied slots when the host launches the campaign
	rng             *rand.Rand
	seed            int64
	nextID          protocol.EntityID
	events          []protocol.Event
	saved           map[string]*Player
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
	d.SetCampaignBossLocks()
	if seed == 0 {
		seed = 1
	}
	return &World{
		Ghosts: make(map[protocol.EntityID]*Player), Dungeon: d, Players: make(map[protocol.EntityID]*Player), Enemies: make(map[protocol.EntityID]*Enemy),
		Projectiles: make(map[protocol.EntityID]*Projectile), Traps: make(map[protocol.EntityID]*Trap),
		roomParty: make(map[protocol.RoomID]int), rng: rand.New(rand.NewSource(seed)), seed: seed, nextID: 100, Checkpoint: d.Start, saved: make(map[string]*Player),
	}
}

func (w *World) Seed() int64 { return w.seed }

func (w *World) newID() protocol.EntityID { w.nextID++; return w.nextID }

func validName(name string) bool {
	name = strings.TrimSpace(name)
	return name != "" && len(name) <= 24
}

func (w *World) AddPlayer(id protocol.EntityID, name string, classID protocol.ClassID) error {
	if w.practice != nil && len(w.Players) > len(w.practice.allies) {
		return fmt.Errorf("solo training only")
	}
	if len(w.Players) >= protocol.MaxParty {
		return fmt.Errorf("server is full (3 players)")
	}
	if !validName(name) {
		return fmt.Errorf("name must contain 1-24 bytes")
	}
	name = strings.TrimSpace(name)
	for _, p := range w.Players {
		if w.practice != nil && w.practice.allies[p.ID] {
			continue
		}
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
	if saved, ok := w.saved[name]; ok && (saved.Class == classID || w.practice != nil) {
		p = saved
		// A gate may have closed over the saved position without a room change.
		if !p.Dead {
			for _, room := range w.Dungeon.Rooms {
				if room.State != dungeon.RoomActive {
					continue
				}
				if !w.allyPositionFree(room, p, p.Position) {
					anchor := p
					for _, ally := range w.sortedPlayers() {
						if !ally.Dead && ally.RoomID == room.ID {
							anchor = ally
							break
						}
					}
					if !w.placeAlly(room, anchor, p) {
						return fmt.Errorf("no free position in active room")
					}
				}
				p.RoomID = room.ID
				if w.participants != nil {
					w.participants[p] = true
				}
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
				if w.Areas[i].Area.Owner == oldID {
					w.Areas[i].Area.Owner = id
				}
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
			// Damage-derived threat belongs to the saved hero, not the
			// transient transport ID. Keep the existing target selection
			// and cooldown rules; only move its accumulated input once.
			if oldID != id {
				if threat, ok := enemy.Threat[oldID]; ok {
					enemy.Threat[id] += threat
					delete(enemy.Threat, oldID)
				}
			}
			if enemy.TargetID == oldID && (enemy.Kind == protocol.Gargoyle || enemy.Kind == protocol.CaveSpider || enemy.Kind == protocol.BoneRat || enemy.Kind == protocol.ExplodingSkull || enemy.Kind == protocol.Ghoul || enemy.Kind == protocol.Zombie || enemy.Kind == protocol.Spearman || enemy.Kind == protocol.PossessedKnight || enemy.Kind == protocol.Shieldbearer || enemy.Kind == protocol.Spirit || enemy.Kind == protocol.Mimic || enemy.Kind == protocol.Necromancer) {
				enemy.TargetID = id
			}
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
	} else if w.campaignProgression {
		p.Offer = w.startingOffer(p)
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
	p.chestRoom = ""
	p.chestEpoch++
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
	if w.practice != nil && input.Epoch != w.practice.Epoch {
		return fmt.Errorf("stale training input")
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
	if p.Dead || w.incapacitated(p) {
		input.Move, input.Aim = protocol.Vec2{}, protocol.Vec2{}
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
	if w.practice != nil && len(w.Players) == len(w.practice.allies) {
		return
	}
	if w.Defeat || w.Victory {
		w.Tick++
		return
	}
	if dt <= 0 || dt > .1 {
		dt = config.FixedDelta
	}
	w.Tick++
	w.Time = float32(w.Tick) * config.FixedDelta
	w.advanceLichIntro()
	w.enforceCampaignBossThresholds()
	w.endSpiritVeils()
	w.updateDashEffects()
	w.updateHitEffects()
	for len(w.lightPulses) > 0 && w.Tick >= w.lightPulses[0].Tick+15 {
		w.lightPulses = w.lightPulses[1:]
	}
	// Sample after commands (including dash and reconnect), before ordinary movement.
	var huntStart map[*Player]protocol.Vec2
	if w.king != nil && (w.king.Action == protocol.Pounce || w.king.Action == protocol.Sweep || w.king.Action == protocol.Recover && w.king.LastAction == protocol.Sweep) {
		huntStart = make(map[*Player]protocol.Vec2, len(w.Players)+len(w.Ghosts))
		for _, p := range w.targets() {
			huntStart[p] = p.Position
		}
	}
	// Sample only during the Lich encounter (wave and hostile bolt sweeps).
	var lichMotionStart map[*Player]protocol.Vec2
	if w.lich != nil {
		lichMotionStart = make(map[*Player]protocol.Vec2, len(w.Players)+len(w.Ghosts))
		for _, h := range w.targets() {
			lichMotionStart[h] = h.Position
		}
	}
	// Capture ordinary player movement only while a spear is committed.
	var spearMotionStart map[*Player]protocol.Vec2
	for _, e := range w.Enemies {
		if e.Kind == protocol.Spearman && !e.Dead {
			if _, active := config.SpearTiming(e.State); active > 0 {
				spearMotionStart = make(map[*Player]protocol.Vec2, len(w.Players)+len(w.Ghosts))
				for _, h := range w.targets() {
					spearMotionStart[h] = h.Position
				}
				break
			}
		}
	}
	w.updatePlayers(dt)
	w.collectCryptKey()
	if w.practice != nil {
		w.leaveYard()
	}
	w.updateRoomActivation()
	for _, hero := range w.Players {
		if len(hero.pending) == 0 {
			continue
		}
		var room protocol.RoomID
		if !hero.Dead && !w.inCombat() {
			drop, _ := w.nearbyDrop(hero)
			room = drop.Room
		}
		if hero.chestRoom != "" && hero.chestRoom != room {
			hero.chestEpoch++
		}
		hero.chestRoom = room
	}
	w.updateSkills(dt)
	beforeEnemyShots := w.nextID
	w.updateEnemies(dt)
	w.resolveEnemyCollisions()
	w.interceptNewWardShots46(dt, beforeEnemyShots)
	w.updateProjectiles(dt, lichMotionStart)
	w.updateTraps(dt)
	// A lethal shot on the impact tick still cancels a pending bite or blast.
	w.resolveSwarmAttacks()
	w.resolveUndead()
	w.resolveGolems()
	w.resolveDarkCasts()
	w.resolveSpears(spearMotionStart)
	w.resolveSpirits()
	w.resolveTraits()
	w.resolveRunes()
	w.resolveKing(huntStart)
	w.resolveLich(lichMotionStart)
	// Resolve lethal hits from the whole tick before granting a room clear.
	if w.king != nil && w.king.boss.Dead {
		w.finishKing()
		w.checkCombatEnd()
		return
	}
	if w.lich != nil && w.lich.boss.Dead {
		w.finishLich()
		w.checkCombatEnd()
		return
	}
	w.checkGroupWipe()
	if !w.Defeat {
		w.checkCombatEnd()
		// A full clear wins ties with infection, including the last wave.
		w.resolveInfections()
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
		w.expireConditions(p)
		p.tickSkills(dt)
	}
	for _, p := range w.Players {
		w.expireConditions(p)
		if p.AttackCooldown > 0 {
			p.AttackCooldown -= dt
			if p.Class == protocol.Guardian && p.AttackCooldown < .00001 {
				p.AttackCooldown = 0
			}
		}
		if p.DashCooldown > 0 {
			p.DashCooldown -= dt
		}
		p.tickSkills(dt)
		if p.Dead {
			p.AttackPending = false
			p.swordStep = 0
			p.Velocity = protocol.Vec2{}
			continue
		}
		definition := config.Classes[p.Class]
		regen := definition.ManaRegen
		if w.passiveActive(p) {
			var bonus float32
			if w.participants[p] {
				bonus = p.bonus(protocol.AmberVessel)
			}
			if p.Resources.Ordinary == 0 {
				bonus += w.passive(p, config.Focus)
			}
			regen *= 1 + bonus
		}
		p.Resources.Mana = min32(p.Resources.MaxMana, p.Resources.Mana+regen*dt)
		feared := p.conditions.Active(protocol.Fear, w.Tick)
		if !feared && p.Input.Aim != (protocol.Vec2{}) {
			p.Aim = p.Input.Aim
		}
		before := p.Position // Snapshot velocity includes the physical sword step.
		w.updatePlayerAttack(p, dt)
		p.InputAge += dt
		move := protocol.Vec2{}
		if !feared && p.InputAge <= config.InputTimeout && p.RootedUntil <= w.Time && p.StunnedUntil <= w.Time {
			move = p.Input.Move
		}
		speed := config.PlayerSpeed
		if p.RoomID != w.curse.Room {
			switch w.Dungeon.Room(p.RoomID).GroundAt(p.Position) {
			case dungeon.Fortress:
				speed *= 1.18
			case dungeon.Cistern:
				speed *= .82
			}
		}
		if p.deal.Chains && w.participants[p] {
			speed *= .9
		}
		if p.spursUntil > w.Time && w.participants[p] {
			speed *= 1 + p.bonus(protocol.WindSpurs)
		}
		if p.HasteUntil > w.Time {
			speed *= 1.3
		}
		if w.inSpiderWeb(p) {
			speed *= config.SpiderWebSpeed
		}
		if p.SlowUntil > w.Time {
			speed *= .45
		}
		p.Velocity = move.Mul(speed)
		if feared && p.RootedUntil <= w.Time {
			p.Position = w.flee(p, speed*dt)
			if p.Position != before {
				p.Aim = p.Position.Sub(before).Normalize()
			}
		} else {
			p.Position = w.moveHero(p.Position, p.Velocity.Mul(dt))
		}
		if dt > 0 {
			p.Velocity = p.Position.Sub(before).Mul(1 / dt)
		}
		p.RoomID = w.Dungeon.FindRoom(p.Position)
	}
}

// Walking and dash samples share the same threshold constraints.
func (w *World) moveHero(from, delta protocol.Vec2) protocol.Vec2 {
	pos := w.Dungeon.Move(from, delta, config.PlayerRadius)
	if safe, blocked := w.Dungeon.CampaignBossCorrection(pos); blocked {
		pos = safe
	}
	if door := w.Dungeon.RewardThreshold(pos); door != nil {
		side := door.Inward.Perp()
		half := door.Width/2 - config.PlayerRadius
		offset := min(half, max(-half, pos.Sub(door.Position).Dot(side)))
		center := door.Position.Sub(door.Inward.Mul(dungeon.EntryClearance))
		pos = center.Add(side.Mul(offset))
		if !w.Dungeon.CanOccupy(pos, config.PlayerRadius) {
			pos = center
		}
	}
	return pos
}

func (w *World) updateRoomActivation() {
	if w.Victory || w.inCombat() {
		return
	}
	for _, p := range w.sortedPlayers() {
		room := w.Dungeon.Room(p.RoomID)
		if w.practice != nil && w.practice.allies[p.ID] {
			continue
		}
		if p.Dead || room == nil || room.Visited || !w.clearOfDoors(p.Position, room) {
			continue
		}
		if !w.Dungeon.CampaignBossReady(room) || room.State == dungeon.RoomIdle && w.waitingForReward() {
			continue
		}
		if !w.gatherParty(room, p) {
			continue
		}
		if w.practice != nil {
			w.trainingRoom(p, room)
		}
		room.Visited = true
		if room.Portal > 0 {
			w.portalReady[room.Portal] = w.Tick + config.PortalWarmupTicks
		}
		w.Dungeon.SetCampaignBossLocks()
		if room.State == dungeon.RoomIdle {
			w.startRoom(room)
		} else {
			if room.Mimic {
				w.placeLure(room)
			}
			w.discoverFountain(room)
		}
		return
	}
}

func (w *World) gatherParty(room *dungeon.Room, leader *Player) bool {
	players := w.sortedPlayers()
	for _, p := range players {
		if p.Dead || p == leader {
			continue
		}
		if !w.placeAlly(room, leader, p) {
			return false
		}
	}
	return true
}

// Search outward from the entrant, keeping the doorway clear.
func (w *World) placeAlly(room *dungeon.Room, leader, p *Player) bool {
	for ring := 1; ring <= 4; ring++ {
		for dx := -ring; dx <= ring; dx++ {
			for dy := ring; dy >= -ring; dy-- {
				if dx != -ring && dx != ring && dy != -ring && dy != ring {
					continue
				}
				pos := leader.Position.Add(protocol.Vec2{X: float32(dx) * 1.2, Y: float32(dy) * 1.2})
				if w.allyPositionFree(room, p, pos) {
					p.Position = pos
					p.RoomID = room.ID
					p.Velocity = protocol.Vec2{}
					return true
				}
			}
		}
	}
	return false
}

func (w *World) allyPositionFree(room *dungeon.Room, p *Player, pos protocol.Vec2) bool {
	if !room.Bounds.Contains(pos) || !w.Dungeon.CanOccupy(pos, config.PlayerRadius) || !w.clearOfDoors(pos, room) {
		return false
	}
	for _, other := range w.Players {
		if other != p && !other.Dead && pos.Distance(other.Position) < 2*config.PlayerRadius {
			return false
		}
	}
	return true
}

func (w *World) clearOfDoors(pos protocol.Vec2, room *dungeon.Room) bool {
	for _, door := range w.Dungeon.RoomDoors(room) {
		if door.Near(pos) {
			return false
		}
	}
	return true
}

func (w *World) startRoom(room *dungeon.Room) {

	// Keep death effects through cleanup, but never replicate earlier fights forever.
	for id, e := range w.Enemies {
		if e.Dead {
			delete(w.Enemies, id)
		}
	}
	if w.curse.Open {
		w.curse = protocol.Curse{}
	}
	// Saved heroes retain their pointer through disconnects and ID changes.
	w.participants = make(map[*Player]bool)
	for _, hero := range w.Players {
		if !hero.Dead {
			w.participants[hero] = true
		}
	}
	room.State = dungeon.RoomActive
	w.Dungeon.SetCampaignBossLocks()
	w.Dungeon.SetRoomDoors(room, true)
	w.emit(protocol.Event{Kind: protocol.EventCombatStart, RoomID: room.ID, Text: "Combat started: " + room.Name})
	w.wave = protocol.WaveState{}
	w.LockExpeditionParty() // also supports standalone simulation without a lobby
	size := w.expeditionSize()
	w.roomParty[room.ID] = size
	if len(room.Waves) > 0 {
		w.hordeParty = size
		w.wave = protocol.WaveState{RoomID: room.ID, Total: len(room.Waves)}
		w.releaseWave(room)
	}
	for _, spawn := range room.PartySpawns(size) {
		if size > 1 && w.Dungeon.IsMaze() && room.Role == dungeon.RoleCombat {
			spawn = w.clearPartySpawn(room, spawn)
		}
		e := w.spawnEnemy(room, spawn)
		if w.practice != nil {
			if room.ID == "heal" && e.Kind == protocol.SkeletonWarrior {
				e.HP *= .25
			}
			if e.Kind == protocol.Morgrave && w.practice.Boss != 0 {
				e.HP = e.MaxHP * (config.KingSecond - .001)
				w.kingPhase()
				if w.practice.Boss == 2 {
					// Training-only shortcut: begin the hunt after the transition.
					w.king.set(protocol.Approach, w.Tick, 0)
				}
			}
		}
	}
}
func (w *World) spawnEnemy(room *dungeon.Room, spawn dungeon.Spawn) *Enemy {
	definition := config.Monsters[spawn.Kind]
	multiplier := float32(1)
	if spawn.Elite {
		multiplier = 1.6
	}
	e := &Enemy{trait: spawn.Trait, ID: w.newID(), RoomID: room.ID, Kind: spawn.Kind, Position: spawn.Position, Aim: protocol.Vec2{Y: -1}, HP: definition.MaxHP * multiplier, MaxHP: definition.MaxHP * multiplier,
		Damage: definition.Damage, Radius: definition.Radius, Elite: spawn.Elite, Threat: make(map[protocol.EntityID]float32), State: string(ai.SelectTarget)}
	if spawn.Elite {
		e.Damage *= 1.35
	}
	if e.Kind == protocol.Gargoyle {
		w.initGargoyle(e, room)
	}
	if spawn.Kind == protocol.Spirit {
		e.DodgeCooldown = 3
	}
	if spawn.Kind == protocol.SkeletonArcher {
		if e.trait == protocol.ThunderMark {
			e.nextMark = w.Tick + 4*protocol.TickRate
		}
		brainSeed := w.seed + int64(e.ID)*7919
		if w.practice != nil {
			brainSeed = w.seed + int64(spawn.Position.X)*7919 + int64(spawn.Position.Y)
		}
		e.Brain = ai.NewArcherBrain(brainSeed)
	}
	if spawn.Kind == protocol.SkeletonCleric {
		e.HealCharges = 3
		e.HealCooldown = 1.5
	}
	w.Enemies[e.ID] = e
	if e.Kind == protocol.Morgrave {
		w.startKing(room, e)
	} else if e.Kind == protocol.Lich {
		w.startLich(room, e)
	}
	return e
}

func (p *Player) recoverCombatCells(count int) {
	r := &p.Resources
	r.Ordinary = min(r.Ordinary+count, r.MaxOrdinary)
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
		if len(room.Waves) > 0 {
			if !w.advanceWave(room, alive) {
				continue
			}
		} else if alive > 0 {
			continue
		}
		w.cureInfections(room.ID)
		if w.mimic != nil && w.mimic.RoomID == room.ID {
			w.finishMimic(room)
			continue
		}
		w.dropCryptKey(room)
		finalParticipants := w.participants
		w.totals.Rooms++
		if room.Role == dungeon.RoleMiniboss {
			w.totals.Morgrave++
		}
		if room.Role == dungeon.RoleFinal {
			w.totals.Lich++
		}
		w.rewardCombat(room)
		if room.Mimic {
			w.placeLure(room)
		}
		room.State = dungeon.RoomCleared
		if room.ID == w.curse.Room {
			w.curse.Open = true
			for _, p := range w.Players {
				p.rune = protocol.Rune{}
			}
			for _, p := range w.saved {
				p.rune = protocol.Rune{}
			}
		}
		w.Dungeon.SetRoomDoors(room, false)
		w.syncRewardLocks()
		cells := 2
		message := "Room cleared. Cleric recovers up to 2 ordinary cells."
		if w.campaignProgression && w.expeditionSize() > 1 && room.Role == dungeon.RoleCombat && len(room.Waves) == 0 {
			cells = 1
			message = "Room cleared. Cleric recovers 1 ordinary cell."
		}
		for _, p := range w.Players {
			p.recoverCombatCells(cells)
		}
		for _, p := range w.saved {
			p.recoverCombatCells(cells)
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
		w.emit(protocol.Event{Kind: protocol.EventCombatEnd, RoomID: room.ID, Text: message})
		if room.Role == dungeon.RoleFinal || w.practice != nil && room.ID == "king" {
			w.discoverFountain(room)
			w.Victory = true
			w.syncRewardLocks()
			w.emit(protocol.Event{Kind: protocol.EventVictory, RoomID: room.ID, Text: "Dungeon completed — the party is victorious!"})
			w.completeClassParticipants(room, finalParticipants)
		}
	}
}

func (w *World) checkGroupWipe() {
	if len(w.Players) == 0 {
		return
	}
	for _, p := range w.Players {
		if !p.Dead && (w.practice == nil || !w.practice.allies[p.ID]) {
			return
		}
	}
	if w.king != nil {
		w.finishKing()
	}
	if w.lich != nil {
		w.finishLich()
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
	s := protocol.Snapshot{Stats: w.runStats(), LightPulses: append([]protocol.LightPulse(nil), w.lightPulses...), Wave: w.publicWave(), WaitingForReward: w.waitingForReward(), Tick: w.Tick, Defeat: w.Defeat, Victory: w.Victory, Dashes: append([]protocol.DashEffect(nil), w.DashEffects...), Hits: append([]protocol.HitEffect(nil), w.HitEffects...)}
	for id := 1; id < len(w.portalReady); id++ {
		if w.portalActive(id) {
			s.ActivePortals |= 1 << id
		}
	}
	if w.practice != nil {
		s.Training = w.practice.TrainingState
	}
	for _, g := range w.Ghosts {
		if !g.Dead {
			s.Ghosts = append(s.Ghosts, playerState(g))
		}
	}
	for _, a := range w.Areas {
		if _, expanded := expandedSkills[a.Skill]; expanded || a.Skill == protocol.Cleave || a.Skill == protocol.Shout || a.Skill == protocol.Rain || a.Skill == protocol.Wave || a.Skill == protocol.Sanctuary {
			a.Area.Owner = a.owner
		}
		a.Area.Path = slices.Clone(a.Area.Path)
		s.Areas = append(s.Areas, a.Area)
	}
	for _, p := range w.sortedPlayers() {
		state := playerState(p)
		state.Portal, state.PortalTick = w.portalAt(p), p.portalTick
		state.CanOpenCrypt = w.canOpenCrypt(p)
		state.Awakening = w.awakeningFor(p)
		if p.deal.Chains || w.practice != nil || len(p.Relics.History) > 0 || len(p.pending) > 0 {
			r := p.Relics
			r.History = slices.Clone(r.History)
			r.Locked = w.inCombat() || p.Dead || w.Victory || w.Defeat
			if !r.Locked && p.Offer.Token == 0 {
				r.Nearby, r.OfferToken = w.nearbyDrop(p)
			}
			state.Relics = &r
		}
		state.Rune = p.rune
		state.Deal = w.dealFor(p)
		s.Players = append(s.Players, state)
	}
	if w.cryptKey != nil {
		key := *w.cryptKey
		s.CryptKey = &key
	}
	if w.king != nil {
		s.King = w.king.snapshot()
	}
	if w.lich != nil {
		s.Lich = w.lich.snapshot()
	}
	enemies := make([]*Enemy, 0, len(w.Enemies))
	for _, e := range w.Enemies {
		if e.consumed {
			continue
		}
		enemies = append(enemies, e)
	}
	sort.Slice(enemies, func(i, j int) bool { return enemies[i].ID < enemies[j].ID })
	for _, e := range enemies {
		var left float32
		if e.State == "lunge" && !e.AttackHitDone && !e.Dead {
			left = max(0, e.StateLeft-(config.LungeDuration-config.LungeImpact))
		}
		var trait protocol.Trait
		var commander protocol.EntityID
		if w.traitActive(e) {
			trait = e.trait
			commander = w.commander(e)
			for _, a := range e.areas {
				a.Strikes = append([]protocol.StormStrike(nil), a.Strikes...)
				s.TraitAreas = append(s.TraitAreas, a)
			}
		}
		state := protocol.EnemyState{Trait: trait, CommandedBy: commander, ImpactTick: e.ImpactTick, PhaseTick: e.PhaseTick, SwarmPoint: e.SwarmPoint, RootUntil: e.RootUntil, BurnUntil: e.BurnUntil, TauntUntil: e.TauntUntil, LungeLeft: left, ID: e.ID, RoomID: e.RoomID, Kind: e.Kind, Position: e.Position, Velocity: e.Velocity, Aim: e.Aim, HP: e.HP, MaxHP: e.MaxHP, State: e.State, TargetID: e.TargetID, HealTargetID: e.HealTargetID, Dead: e.Dead, SlowUntil: e.SlowUntil}
		if e.Kind == protocol.CaveSpider {
			state.Spider = e.spiderPose()
		}
		if e.Kind == protocol.PossessedKnight && !e.Dead && e.State != config.KnightAdvance && e.StrikeDirection.Length() > .001 {
			state.Aim = e.Position.Add(e.StrikeDirection)
		}
		if e.gargoyleSleeping {
			state.State = protocol.GargoyleStone
			state.TargetID = 0
		}
		state.GolemBreaks, state.GolemMantleTick, state.GolemBreastTick = e.golemBreaks, e.golemMantleTick, e.golemBreastTick
		state.BoneShield, state.RaisedBy = e.boneShield, e.raisedBy
		if h := e.former; h != nil {
			state.FormerID, state.FormerName, state.FormerClass = h.ID, h.Name, h.Class
		}
		s.Enemies = append(s.Enemies, state)
	}
	for _, p := range w.Projectiles {
		s.Projectiles = append(s.Projectiles, protocol.ProjectileState{ID: p.ID, Kind: p.Kind, OwnerID: p.OwnerID, Hostile: p.Hostile, Position: p.Position, Velocity: p.Velocity, SpawnPosition: p.SpawnPosition, Height: p.Height, Radius: p.Radius, Life: p.Life})
	}
	for _, t := range w.Traps {
		s.Traps = append(s.Traps, protocol.TrapState{Radius: t.Radius, ID: t.ID, OwnerID: t.OwnerID, Position: t.Position, Hostile: t.Hostile, Armed: t.ArmTime <= 0, Triggered: t.Triggered, ArmTime: t.ArmTime, Life: t.Life})
	}
	s.Chests = slices.Clone(w.chests)
	if !w.inCombat() && w.lure != nil {
		lure := *w.lure
		s.Lure = &lure
	}
	showThresholds := !w.inCombat() && !w.Victory
	previewParty := w.expeditionSize()
	for _, room := range w.Dungeon.AllRooms() {
		left := 0
		for _, e := range w.Enemies {
			if e.RoomID == room.ID && !e.Dead && !e.gargoyleSleeping {
				left++
			}
		}
		if room.Visited && room.ID == w.curse.Room {
			s.Curse = w.curse
			if !s.Curse.Open {
				s.Curse.Position = protocol.Vec2{}
			}
		}
		for _, e := range w.Dungeon.Neighbors(room.ID) {
			if !room.Visited && !w.Dungeon.Room(e.To).Visited {
				continue
			}
			party := w.roomParty[room.ID]
			if party == 0 {
				party = previewParty
			}
			danger, err := room.PartyDanger(party)
			if err != nil {
				break
			}
			bones := uint8(1)
			switch danger.Band {
			case dungeon.Medium:
				bones = 2
			case dungeon.High:
				bones = 3
			}
			h := protocol.Threshold{Room: room.ID, Bones: bones, Blood: room.ID == w.bloodRoom || room.ID == w.curse.Room}
			s.Scenery = append(s.Scenery, h)
			if !room.Visited && showThresholds {
				h.Horde = danger.Horde
				s.Thresholds = append(s.Thresholds, h)
			}
			break
		}
		var boss protocol.EnemyKind
		if room.Visited {
			for _, spawn := range room.Spawns {
				if spawn.Kind == protocol.Morgrave || spawn.Kind == protocol.Lich {
					boss = spawn.Kind
					break
				}
			}
		}
		s.Rooms = append(s.Rooms, protocol.RoomState{Visited: room.Visited, ID: room.ID, Name: room.Name, State: room.State, EnemiesLeft: left, Boss: boss, PortalReadyTick: w.portalReady[room.Portal]})
		for _, door := range w.Dungeon.RoomDoors(room) {
			s.Doors = append(s.Doors, protocol.DoorState{ID: door.ID, Position: door.Position, Width: door.Width, Closed: door.Blocked(), KeyLocked: w.Dungeon.VisibleKeySeal(door)})
		}
	}
	for _, f := range w.Dungeon.Fountains {
		s.Fountains = append(s.Fountains, protocol.FountainState{ID: f.ID, Position: f.Position, Active: f.Active})
	}
	return s
}

func playerState(p *Player) protocol.PlayerState {
	aim := p.Aim
	if p.Class == protocol.Guardian && p.AttackPending {
		aim = p.AttackAim
	}
	cooldowns := make(map[protocol.AbilitySlot]float32, len(p.Cooldowns))
	for slot, id := range p.Skills {
		if cd := p.Cooldowns[id]; cd > 0 {
			cooldowns[slot] = cd
		}
	}
	return protocol.PlayerState{ID: p.ID, Name: p.Name, Class: p.Class, Position: p.Position, Velocity: p.Velocity, Aim: aim, RoomID: p.RoomID, Resources: p.Resources, Level: p.Level, Dead: p.Dead, Cooldowns: cooldowns,
		Conditions: p.conditionSnapshot(), SwordStep: p.swordStep, AvatarStart: p.AvatarStart, IgnitedUntil: p.ignitedUntil, HolyFireUntil: p.holyFireUntil,
		AttackCooldown: p.AttackCooldown, AttackPending: p.AttackPending, AttackStateLeft: p.AttackStateLeft, AttackDuration: p.AttackDuration, DashCooldown: p.DashCooldown, ShieldUntil: p.ShieldUntil, AvatarUntil: p.AvatarUntil, HasteUntil: p.HasteUntil, TemporaryHP: p.TemporaryHP, SlowUntil: p.SlowUntil, RootedUntil: p.RootedUntil, StunnedUntil: p.StunnedUntil, ControlImmuneUntil: p.ControlImmuneUntil, InvulnerableUntil: p.InvulnerableUntil,
		SpringExhausted: p.springExhausted, BasicProgress: p.BasicProgress, Upgrades: maps.Clone(p.Upgrades), EmpoweredArrow: p.EmpoweredArrow, Decoy: p.Decoy, Skills: maps.Clone(p.Skills), Used: maps.Clone(p.Used), Offer: p.Offer, RewardHistory: slices.Clone(p.RewardHistory)}
}

func (w *World) enemyHit(source protocol.EntityID, p *Player, damage float32) {
	var incoming protocol.Vec2
	if e := w.Enemies[source]; e != nil {
		incoming = p.Position.Sub(e.Position)
	}
	w.enemyHitAlong(source, p, damage, incoming)
}

func (w *World) enemyHitAlong(source protocol.EntityID, p *Player, damage float32, incoming protocol.Vec2) {
	before := p.Resources.HP
	w.damagePlayerAlong(p, damage, incoming)
	if w.onEnemyHit != nil && before > p.Resources.HP {
		w.onEnemyHit(source, p.ID, before-p.Resources.HP)
	}
}

func (w *World) damagePlayer(p *Player, damage float32) {
	w.damagePlayerAlong(p, damage, protocol.Vec2{})
}

func (w *World) damagePlayerAlong(p *Player, damage float32, incoming protocol.Vec2) {
	if p.Dead || p.InvulnerableUntil > w.Time {
		return
	}
	damage = w.guardian46aGuard(p, damage, incoming)
	if p.RoomID != w.curse.Room && w.Dungeon.Room(p.RoomID).GroundAt(p.Position) == dungeon.Chapel {
		damage *= .82
	}
	if damage <= 0 {
		return
	}
	if damage > 0 && !p.runeUsed && p.Owner == 0 && w.curse.WithRune && !w.curse.Open && p.RoomID == w.curse.Room && w.Dungeon.Room(p.RoomID).State == dungeon.RoomActive {
		p.runeUsed = true
		p.rune = protocol.Rune{Position: p.Position, Due: w.Tick + protocol.RuneDelay}
	}
	if p.ShieldUntil > w.Time {
		p.shieldCaster.credit(p.shieldSkill, protocol.SkillStats{Blocked: damage * .6})
		damage *= .4
	}
	if field := w.sanctuaryAt(p); field != nil {
		before := damage
		damage *= .65
		// Use the same sequential reduction that actually happened after
		// Aegis. A second overlapping Sanctuary never grants extra credit;
		// summons and decoys do not inflate a player's support statistics.
		if p.Owner == 0 && !p.Decoy {
			w.contributor(field.owner).credit(protocol.Sanctuary, protocol.SkillStats{Blocked: before - damage})
		}
	}
	if p.deal.Chains && w.participants[p] {
		damage *= .85
	}
	var absorb float32
	if p.AvatarUntil > w.Time {
		absorb = min(p.TemporaryHP, damage)
		p.TemporaryHP -= absorb
		damage -= absorb
	}
	if damage > 0 && w.participants[p] && !p.sealUsed {
		damage *= 1 - p.bonus(protocol.StoneSeal)
		p.sealUsed = true
	}
	before := p.Resources.HP
	if before*100 <= p.Resources.MaxHP*config.ResolveHP {
		damage *= 1 - w.passive(p, config.Resolve)
	}
	p.Resources.HP = max32(0, p.Resources.HP-damage)
	if w.practice != nil && w.practice.Immortal && !w.practice.allies[p.ID] {
		p.Resources.HP = max(1, p.Resources.HP)
	}
	p.stats.Taken += before - p.Resources.HP
	if absorb > 0 {
		p.credit(protocol.Avatar, protocol.SkillStats{Blocked: absorb})
	}
	w.recordHit(p.ID, p.Position, before-p.Resources.HP, absorb, incoming)
	w.rememberCountercutWound(p, before)
	if p.Resources.HP < before && w.passive(p, config.Counter) > 0 {
		p.passive.until = w.Time + config.CounterWindow
	}
	if p.Resources.HP == 0 {
		w.playerDeath(p)
	}
}

func (w *World) playerDeath(p *Player) {
	p.Resources.HP = 0
	p.passive = passiveCombat{}
	p.stats.Deaths++
	p.Dead = true
	p.resetConditions()
	p.spursUntil = 0
	p.ignitedUntil, p.nextIgnition, p.holyFireUntil = 0, 0, 0
	p.rune = protocol.Rune{}
	w.syncRewardLocks()
	p.Velocity = protocol.Vec2{}
	if p.Owner != 0 {
		delete(w.Ghosts, p.ID)
		return
	}
	w.emit(protocol.Event{Kind: protocol.EventDeath, PlayerID: p.ID, Text: p.Name + " died"})
}

func (w *World) damageEnemy(e *Enemy, damage float32, source protocol.EntityID) {
	w.skillDamage(e, damage, source, protocol.BasicAttack)
}
func (w *World) skillDamage(e *Enemy, damage float32, source protocol.EntityID, skill protocol.SkillID) {
	w.dealHit(e, damage, source, skill, w.contributor(source))
}
func (w *World) dealHit(e *Enemy, damage float32, source protocol.EntityID, skill protocol.SkillID, credit *Player) {
	w.dealDirectionalHit(e, damage, source, skill, credit, protocol.Vec2{}, false)
}

// A zero direction denotes an area, ongoing effect or undirected damage. Do not
// derive its angle from the caster: a blast remains a blast even in front.
func (w *World) dealDirectionalHit(e *Enemy, damage float32, source protocol.EntityID, skill protocol.SkillID, credit *Player, from protocol.Vec2, intercepted bool) {
	if !e.targetable() {
		return
	}
	if e.gargoyleSleeping && damage > 0 {
		at := e.Aim
		if attacker := w.Players[source]; attacker != nil {
			at = attacker.Position
		}
		w.wakeGargoyle(e, at, true)
	} else if e.Kind == protocol.Gargoyle && e.State == protocol.GargoyleWake && e.PhaseTick == w.Tick && damage > 0 {
		e.ImpactTick = e.PhaseTick + config.GargoyleWakeTicks + config.GargoyleFirstHitTicks
		e.gargoyleGrace = e.ImpactTick
	}
	if e.Kind == protocol.Lich && w.lich != nil && w.lich.boss == e && w.lichShield() {
		return
	}
	if attacker := w.Players[source]; attacker != nil && attacker.conditions.Active(protocol.Weakness, w.Tick) {
		damage *= .75
	}
	if e.Kind == protocol.Morgrave && w.king != nil && w.king.Action == protocol.Exposed && w.Tick < w.king.End {
		damage *= config.KingMultiplier
	}
	guarded := w.absorbGuard(e, damage, from, intercepted)
	damage -= guarded
	absorbed := min(e.boneShield, max(0, damage))
	e.boneShield -= absorbed
	damage -= absorbed
	before := e.HP
	e.HP = max32(0, e.HP-damage)
	if e.Kind == protocol.BoneGolem && before > e.HP {
		w.splitGolem(e)
	}
	if e.Kind == protocol.Mimic && e.captive != nil && (e.HP == 0 || e.healStartHP-e.HP >= config.MimicReleaseDamage) {
		w.releaseCaptive(e)
		e.interrupt(w.Tick)
	}
	if e.Kind == protocol.Necromancer && damage+absorbed > 0 {
		if (e.State == protocol.RaiseDead || e.State == protocol.LifeDrain) && e.healStartHP-e.HP-e.boneShield >= config.DarkInterrupt {
			e.interrupt(w.Tick)
		}
		if !e.shieldUsed && e.HP > 0 && e.HP <= .43*e.MaxHP {
			e.boneShield, e.shieldUsed = config.BoneShieldHP, true
			e.healStartHP += e.boneShield
		}
	}
	if e.State == "devour" && e.HP < before {
		e.interrupt(w.Tick)
	}
	credit.creditHit(e, skill, before-e.HP)
	w.recordHit(e.ID, e.Position, before-e.HP, absorbed+guarded, protocol.Vec2{})
	if e.Threat == nil {
		e.Threat = make(map[protocol.EntityID]float32)
	}
	e.Threat[source] += damage + guarded
	if p := w.Players[source]; p != nil {
		p.LastTarget = e.ID
	}
	if e.HP == 0 {
		e.areas = nil
		e.markHit = nil
		e.markTarget = nil
		e.ImpactTick = 0
		e.PhaseTick = w.Tick
		e.Dead = true
		w.hordeKill(e, source)
		e.Velocity = protocol.Vec2{}
		if e.Brain != nil {
			e.Brain.Kill()
		}
		e.State = string(ai.Dead)
		if e.Kind == protocol.Necromancer {
			w.dismissRaised(e)
		}
	}
	if e.Kind == protocol.Morgrave && !e.Dead && w.king != nil {
		w.kingPhase()
	}
	if w.lich != nil {
		switch e.Kind {
		case protocol.SkeletonCleric:
			w.lichWardDamage(e, before-e.HP)
		case protocol.Lich:
			if e == w.lich.boss && !e.Dead {
				w.lichDamageBoss(before - e.HP)
			}
		case protocol.LichCrystal:
			if e.Dead {
				w.lichShield()
			}
		case protocol.LichPrison:
			if e.Dead {
				w.lichReleasePrison(e.ID)
			}
		}
	}
}

func (w *World) reject(id protocol.EntityID, err error) {
	w.emit(protocol.Event{Kind: protocol.EventRejected, PlayerID: id, TargetID: id, Text: err.Error()})
}
