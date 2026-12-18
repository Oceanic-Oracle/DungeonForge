package protocol

import (
	"fmt"
	"math"
)

const (
	Version       = 13
	TickRate      = 30
	SnapshotEvery = 2
)

type Vec2 struct {
	X float32
	Y float32
}

func (v Vec2) Add(o Vec2) Vec2    { return Vec2{v.X + o.X, v.Y + o.Y} }
func (v Vec2) Sub(o Vec2) Vec2    { return Vec2{v.X - o.X, v.Y - o.Y} }
func (v Vec2) Mul(s float32) Vec2 { return Vec2{v.X * s, v.Y * s} }
func (v Vec2) Length() float32    { return float32(math.Sqrt(float64(v.Dot(v)))) }
func (v Vec2) Normalize() Vec2 {
	l := v.Length()
	if l < 0.0001 {
		return Vec2{}
	}
	return v.Mul(1 / l)
}
func (v Vec2) Distance(o Vec2) float32 { return v.Sub(o).Length() }
func (v Vec2) Dot(o Vec2) float32      { return v.X*o.X + v.Y*o.Y }
func (v Vec2) Perp() Vec2              { return Vec2{-v.Y, v.X} }

type ClassID string

const (
	Guardian ClassID = "guardian"
	Ranger   ClassID = "ranger"
	Cleric   ClassID = "cleric"
)

func ParseClass(s string) (ClassID, error) {
	c := ClassID(s)
	switch c {
	case Guardian, Ranger, Cleric:
		return c, nil
	}
	return "", fmt.Errorf("unknown class %q (guardian, ranger or cleric)", s)
}

type EntityID uint64
type RoomID string
type SkillID string

const (
	BasicAttack SkillID = "basic_attack"
	Dash        SkillID = "dash"
	Cleave      SkillID = "cleave"
	Aegis       SkillID = "aegis"
	Shout       SkillID = "shout"
	Avatar      SkillID = "avatar"
	PowerShot   SkillID = "power"
	Snare       SkillID = "snare"
	Rain        SkillID = "rain"
	Hunters     SkillID = "hunters"
	Heal        SkillID = "heal"
	HolyFire    SkillID = "fire"
	Wave        SkillID = "wave"
	Sanctuary   SkillID = "sanctuary"
)

type Upgrade struct {
	Ability SkillID
	Rarity  string
}
type Upgrades map[Upgrade]bool

func (u Upgrades) Dash(rarity string) bool { return u[Upgrade{Ability: Dash, Rarity: rarity}] }

func (u Upgrades) Basic(rarity string) bool { return u[Upgrade{Ability: BasicAttack, Rarity: rarity}] }

type BasicProgress struct{ Rare, Epic, Legendary int }

type Reward struct {
	Upgrade Upgrade
	Stat    string
	Skill   SkillID
}
type Offer struct {
	Fountain string
	Token    uint64
	Choices  [3]Reward
}
type Area struct {
	StrongFinal       bool `json:",omitempty"`
	Path              []Vec2
	Skill             SkillID
	Center, Direction Vec2
	Radius, Until     float32
}
type AbilitySlot string

const (
	SlotQ AbilitySlot = "Q"
	SlotE AbilitySlot = "E"
	SlotR AbilitySlot = "R"
)

type Input struct {
	Sequence uint32
	Move     Vec2
	Aim      Vec2
}

type ActionKind string

const (
	ActionStart      ActionKind = "start"
	ActionAttack     ActionKind = "attack"
	ActionDash       ActionKind = "dash"
	ActionAbility    ActionKind = "ability"
	ActionFountain   ActionKind = "fountain"
	ActionUpgrade    ActionKind = "upgrade"
	ActionSwapSkills ActionKind = "swap_skills"
)

type Action struct {
	Sequence   uint32
	Kind       ActionKind
	Slot       AbilitySlot
	TargetSlot AbilitySlot
	Choice     int
	OfferToken uint64
	AimPoint   Vec2
	HasAim     bool
}

type Hello struct {
	Protocol int
	Name     string
	Class    string
}

type Welcome struct {
	RunID                      uint64
	MapHash                    [32]byte
	Schema, Generator, Attempt int
	Mode                       string
	Fallback                   bool
	ClientID                   EntityID
	PlayerID                   EntityID
	Tick                       uint64
	Seed                       int64
}

type Resources struct {
	HP, MaxHP, Mana, MaxMana               float32
	Ordinary, MaxOrdinary, Heavy, MaxHeavy int
}

type PlayerState struct {
	ID                                    EntityID
	Name                                  string
	Class                                 ClassID
	Position, Velocity, Aim               Vec2
	RoomID                                RoomID
	Resources                             Resources
	Level                                 int
	Dead                                  bool
	Cooldowns                             map[AbilitySlot]float32
	AttackCooldown, DashCooldown          float32
	AttackPending                         bool
	AttackStateLeft, AttackDuration       float32
	ShieldUntil                           float32
	SlowUntil, RootedUntil, StunnedUntil  float32
	ControlImmuneUntil, InvulnerableUntil float32
	Upgrades                              Upgrades
	BasicProgress                         BasicProgress
	EmpoweredArrow                        bool
	Decoy                                 bool
	Skills                                map[AbilitySlot]SkillID
	Used                                  map[string]bool
	Offer                                 Offer
	RewardHistory                         []Reward
	AvatarUntil, HasteUntil, TemporaryHP  float32
}

type EnemyKind string

const (
	SkeletonWarrior EnemyKind = "warrior"
	SkeletonArcher  EnemyKind = "archer"
	SkeletonCleric  EnemyKind = "cleric"
)

type EnemyState struct {
	RootUntil, BurnUntil, TauntUntil float32
	LungeLeft                        float32
	ID                               EntityID
	RoomID                           RoomID
	Kind                             EnemyKind
	Position, Velocity, Aim          Vec2
	HP, MaxHP                        float32
	State                            string
	TargetID                         EntityID
	HealTargetID                     EntityID
	Dead                             bool
	SlowUntil                        float32
}

type ProjectileKind string

const (
	Arrow      ProjectileKind = "arrow"
	Bolt       ProjectileKind = "bolt"
	FireBolt   ProjectileKind = "fire_bolt"
	PowerArrow ProjectileKind = "power_arrow"
	Net        ProjectileKind = "net"
)

type ProjectileState struct {
	ID                 EntityID
	Kind               ProjectileKind
	OwnerID            EntityID
	Hostile            bool
	Position, Velocity Vec2
	SpawnPosition      Vec2
	Height             float32
	Radius, Life       float32
}

type TrapState struct {
	Radius         float32 `json:",omitempty"`
	ID, OwnerID    EntityID
	Position       Vec2
	Hostile, Armed bool
	Triggered      bool
	ArmTime, Life  float32
}

type DoorState struct {
	ID       string
	Position Vec2
	Width    float32
	Closed   bool
}

type RoomState struct {
	Visited     bool
	ID          RoomID
	Name        string
	State       string
	EnemiesLeft int
}

type FountainState struct {
	ID       string
	Position Vec2
	Active   bool
}

type DashEffect struct {
	Teleport  bool
	EntityID  EntityID
	From, To  Vec2
	StartTick uint64
}

type HitEffect struct {
	ID, TargetID EntityID
	Position     Vec2
	Damage       float32
	Tick         uint64
	Heavy        bool
}

type Snapshot struct {
	RunID            uint64
	WaitingForReward bool
	Defeat           bool
	Ghosts           []PlayerState
	Areas            []Area
	WaitingHost      EntityID
	LobbyLimit       int
	Tick             uint64
	Players          []PlayerState
	Enemies          []EnemyState
	Projectiles      []ProjectileState
	Traps            []TrapState
	Dashes           []DashEffect
	Hits             []HitEffect
	Doors            []DoorState
	Rooms            []RoomState
	Fountains        []FountainState
	Victory          bool
}

// RewardOpen controls both the modal and input capture. An offer can be
// pending but suspended while a reconnected hero fights.
func (s Snapshot) RewardOpen(p PlayerState) bool {
	return s.WaitingForReward && p.Offer.Token != 0 && !p.Dead && !s.Defeat && !s.Victory
}

type EventKind string

const (
	EventInfo         EventKind = "info"
	EventCombatStart  EventKind = "combat_start"
	EventCombatEnd    EventKind = "combat_end"
	EventDeath        EventKind = "death"
	EventRespawn      EventKind = "respawn"
	EventFountain     EventKind = "fountain"
	EventUpgradeOffer EventKind = "upgrade_offer"
	EventRejected     EventKind = "rejected"
	EventVictory      EventKind = "victory"
	EventDefeat       EventKind = "defeat"
)

type Event struct {
	Kind               EventKind
	Text               string
	Tick               uint64
	PlayerID, TargetID EntityID
	RoomID             RoomID
}

const MaxParty = 3

type LobbyInfo struct {
	ID           EntityID
	Host         string
	Limit, Count int
	Taken        []ClassID
	Started      bool
}

type MessageKind string

const (
	MessageList     MessageKind = "list"
	MessageCreate   MessageKind = "create"
	MessageEnter    MessageKind = "enter"
	MessageLeave    MessageKind = "leave"
	MessageLobbies  MessageKind = "lobbies"
	MessageMap      MessageKind = "map"
	MessageReady    MessageKind = "ready"
	MessageHello    MessageKind = "hello"
	MessageWelcome  MessageKind = "welcome"
	MessageAction   MessageKind = "action"
	MessageSnapshot MessageKind = "snapshot"
	MessageEvent    MessageKind = "event"
	MessageError    MessageKind = "error"
)

type Message struct {
	Map      []byte
	MapHash  [32]byte
	RunID    uint64
	Lobby    LobbyInfo
	Lobbies  []LobbyInfo
	Kind     MessageKind
	Hello    *Hello
	Welcome  *Welcome
	Action   *Action
	Snapshot *Snapshot
	Event    *Event
	Error    string
}

type SnapshotFragment struct {
	RunID        uint64
	Tick         uint64
	Index, Count uint16
	Data         []byte
}

type Datagram struct {
	RunID    uint64
	Input    *Input
	Snapshot *Snapshot
	Fragment *SnapshotFragment
}
