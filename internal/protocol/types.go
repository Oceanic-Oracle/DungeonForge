package protocol

import (
	"fmt"
	"math"
)

const (
	Version       = 6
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
	ActionStart    ActionKind = "start"
	ActionAttack   ActionKind = "attack"
	ActionDash     ActionKind = "dash"
	ActionAbility  ActionKind = "ability"
	ActionFountain ActionKind = "fountain"
	ActionUpgrade  ActionKind = "upgrade"
)

type Action struct {
	Sequence uint32
	Kind     ActionKind
	Slot     AbilitySlot
	Choice   int
}

type Hello struct {
	Protocol int
	Name     string
	Class    string
}

type Welcome struct {
	ClientID EntityID
	PlayerID EntityID
	Tick     uint64
	Seed     int64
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
	ShieldUntil, DamageBuffUntil          float32
	SlowUntil, RootedUntil, StunnedUntil  float32
	ControlImmuneUntil, InvulnerableUntil float32
	RUnlocked                             bool
	RPower                                int
	PendingUpgrade                        bool
	FountainUsed                          bool
}

type EnemyKind string

const (
	SkeletonWarrior EnemyKind = "warrior"
	SkeletonArcher  EnemyKind = "archer"
	SkeletonCleric  EnemyKind = "cleric"
)

type EnemyState struct {
	LungeLeft               float32
	ID                      EntityID
	RoomID                  RoomID
	Kind                    EnemyKind
	Position, Velocity, Aim Vec2
	HP, MaxHP               float32
	State                   string
	TargetID                EntityID
	HealTargetID            EntityID
	Dead                    bool
	SlowUntil               float32
}

type ProjectileKind string

const (
	Arrow      ProjectileKind = "arrow"
	Bolt       ProjectileKind = "bolt"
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
	WaitingHost EntityID
	LobbyLimit  int
	Tick        uint64
	Players     []PlayerState
	Enemies     []EnemyState
	Projectiles []ProjectileState
	Traps       []TrapState
	Dashes      []DashEffect
	Hits        []HitEffect
	Doors       []DoorState
	Rooms       []RoomState
	Fountains   []FountainState
	Victory     bool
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
	MessageHello    MessageKind = "hello"
	MessageWelcome  MessageKind = "welcome"
	MessageAction   MessageKind = "action"
	MessageSnapshot MessageKind = "snapshot"
	MessageEvent    MessageKind = "event"
	MessageError    MessageKind = "error"
)

type Message struct {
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
	Tick         uint64
	Index, Count uint16
	Data         []byte
}

type Datagram struct {
	Input    *Input
	Snapshot *Snapshot
	Fragment *SnapshotFragment
}
