package protocol

import (
	"fmt"
	"math"
)

const (
	Version       = 59 // v20 training enemy kinds; v58 clients cannot present them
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
	TargetID    EntityID `json:",omitempty"`
	Owner       EntityID `json:",omitempty"`
	CastTick    uint64   `json:",omitempty"`
	VolleyCount int      `json:",omitempty"`
	// Cleave keeps Direction zero for the full circle. Path contains
	// the original aim followed by confirmed contact positions.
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
	Epoch    uint64
	Sequence uint32
	Move     Vec2
	Aim      Vec2
}

type ActionKind string

const (
	ActionAwaken         ActionKind = "awaken"
	ActionClaim          ActionKind = "claim_chest"
	ActionImproveRelic   ActionKind = "improve_relic"
	ActionDismantleRelic ActionKind = "dismantle_relic"
	ActionEquip          ActionKind = "equip_relic"
	ActionStart          ActionKind = "start"
	ActionAttack         ActionKind = "attack"
	ActionDash           ActionKind = "dash"
	ActionAbility        ActionKind = "ability"
	ActionFountain       ActionKind = "fountain"
	ActionPortal         ActionKind = "portal"
	ActionOpenCrypt      ActionKind = "open_crypt"
	ActionDeal           ActionKind = "deal"
	ActionUpgrade        ActionKind = "upgrade"
	ActionSwapSkills     ActionKind = "swap_skills"
)

const TrainingSeed int64 = 260026

const ActionTraining ActionKind = "training"

type Action struct {
	Passive       Passive
	Awakening     AwakeningChoice
	Epoch         uint64
	Command       string
	Upgrade       Upgrade
	Class         ClassID
	Relic         Relic
	RelicRevision uint32
	Chest         RoomID
	Sequence      uint32
	Kind          ActionKind
	Slot          AbilitySlot
	TargetSlot    AbilitySlot
	Choice        int
	OfferToken    uint64
	AimPoint      Vec2
	HasAim        bool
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
	Class                      ClassID // Actual class accepted at join; independent of menu selection.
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

const (
	CurseCost  = 20
	RuneRadius = 1.5
	RuneDelay  = TickRate * 3 / 2
)

type Curse struct {
	Room           RoomID
	Position       Vec2
	WithRune, Open bool
}
type Rune struct {
	Position Vec2
	Due      uint64
}
type Deal struct {
	Token                      uint64
	Upgrade                    Upgrade
	Accepted, Declined, Chains bool
}

func (d Deal) Resolved() bool { return d.Accepted || d.Declined || d.Chains }
func (r Resources) AfterDeal() (float32, float32) {
	limit := r.MaxHP - CurseCost
	return min(r.HP, limit), limit
}

// StartingLoadout identifies the free campaign draft, not a physical fountain.
const StartingLoadout = "starting_loadout"

type PlayerState struct {
	SpringExhausted                       bool        `json:",omitempty"`
	Portal                                int         `json:",omitempty"`
	CanOpenCrypt                          bool        `json:",omitempty"`
	PortalTick                            uint64      `json:",omitempty"`
	Conditions                            *Conditions `json:",omitempty"`
	Awakening                             *Awakening
	IgnitedUntil                          uint64 `json:",omitempty"`
	HolyFireUntil                         uint64 `json:",omitempty"`
	AvatarStart                           uint64 `json:",omitempty"`
	Relics                                *Relics
	Rune                                  Rune
	Deal                                  Deal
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
	SwordStep                             uint8 `json:",omitempty"`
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
	Morgrave        EnemyKind = "morgrave"
	Lich            EnemyKind = "lich"
	LichCrystal     EnemyKind = "lich_crystal"
	LichPrison      EnemyKind = "lich_prison"
	LichAnchor      EnemyKind = "lich_anchor"
	SummonAltar     EnemyKind = "summon_altar"
	BoneRat         EnemyKind = "bone_rat"
	Ghoul           EnemyKind = "ghoul"
	Spirit          EnemyKind = "spirit"
	BoneGolem       EnemyKind = "bone_golem"
	Zombie          EnemyKind = "zombie"
	ExplodingSkull  EnemyKind = "exploding_skull"
	Shieldbearer    EnemyKind = "shieldbearer"
	PossessedKnight EnemyKind = "possessed_knight"
	Spearman        EnemyKind = "spearman"
	SkeletonWarrior EnemyKind = "warrior"
	SkeletonArcher  EnemyKind = "archer"
	SkeletonCleric  EnemyKind = "cleric"
	Necromancer     EnemyKind = "necromancer"
	Mimic           EnemyKind = "mimic"
)

type Trait string

const (
	BurningTrail Trait = "trail"
	ThunderMark  Trait = "thunder"
	Commander    Trait = "commander"
)

// Source and Start identify a cast. Until is the impact tick for thunder.
type StormStrike struct {
	Position  Vec2
	Warn, Hit uint64
}

type TraitArea struct {
	Locked   bool     `json:",omitempty"`
	Target   EntityID `json:",omitempty"`
	Source   EntityID
	Kind     Trait
	Start    uint64
	CastID   EntityID      `json:",omitempty"`
	Strikes  []StormStrike `json:",omitempty"`
	Position Vec2
	Active   bool
	Until    uint64
}

type EnemyState struct {
	GolemBreaks                      uint8       `json:",omitempty"` // 1: mantle lost, 2: breastplate lost. Never derived from healed HP.
	GolemMantleTick, GolemBreastTick uint64      `json:",omitempty"`
	Spider                           *SpiderPose `json:",omitempty"`
	BoneShield                       float32     `json:",omitempty"`
	RaisedBy                         EntityID    `json:",omitempty"`
	FormerID                         EntityID    `json:",omitempty"`
	FormerClass                      ClassID     `json:",omitempty"`
	FormerName                       string      `json:",omitempty"`
	Trait                            Trait
	CommandedBy                      EntityID
	SwarmPoint                       Vec2
	PhaseTick                        uint64 `json:",omitempty"`
	ImpactTick                       uint64 `json:",omitempty"`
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
	SpiritOrb  ProjectileKind = "spirit_orb"
	LichBolt   ProjectileKind = "lich_bolt"
	SoulSickle ProjectileKind = "soul_sickle"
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
	KeyLocked bool `json:",omitempty"` // Campaign crypt seal: missing the shared key. Closed includes all independent locks.
	ID        string
	Position  Vec2
	Width     float32
	Closed    bool
}

type RoomState struct {
	PortalReadyTick uint64    `json:",omitempty"`
	Boss            EnemyKind `json:",omitempty"`
	Visited         bool
	ID              RoomID
	Name            string
	State           string
	EnemiesLeft     int
}

type FountainState struct {
	ID       string
	Position Vec2
	Active   bool
}

type DashEffect struct {
	Bends     []Vec2 `json:",omitempty"` // optional interior corners of a wall-clipped route, presentation only
	Teleport  bool
	EntityID  EntityID
	From, To  Vec2
	StartTick uint64
}

type HitEffect struct {
	BossAction KingAction `json:",omitempty"` // move that caused a Morgrave hit
	BossPush   Vec2       `json:",omitempty"` // actual wall-clipped bash displacement from Position
	Boss       bool       `json:",omitempty"` // authoritative timed contact; align presentation to buffered body clock
	BossLead   float32    `json:",omitempty"` // contact occurred this fraction of a tick before Tick
	// Incoming points along the blow, from source to player. Zero for
	// periodic damage or a hit with no well-defined direction.
	Incoming     Vec2
	Absorbed     float32       `json:",omitempty"` // Temporary HP spent, separate from Damage.
	Sword        *SwordContact `json:",omitempty"`
	Low          bool          `json:",omitempty"`
	ID, TargetID EntityID
	Position     Vec2
	Damage       float32
	Tick         uint64
	Heavy        bool
}

type SwordContact struct {
	Owner     EntityID
	Step      uint8
	Direction Vec2
	Kill      bool
}

const Emerging = "emerging"

type WavePhase string

const (
	WaveWarning  WavePhase = "warning"
	WaveActive   WavePhase = "active"
	WavePause    WavePhase = "pause"
	WaveComplete WavePhase = "complete"
)

type WaveState struct {
	RoomID        RoomID
	Phase         WavePhase
	Number, Total int
	NextTick      uint64
	Warnings      []Vec2
}

// Threshold carries only scenery shared by the accessible entrances.
type Threshold struct {
	Room         RoomID
	Bones        uint8
	Horde, Blood bool
}

type KingAction string

const (
	Approach KingAction = "approach"
	Sweep    KingAction = "sweep"
	// KingHew now fractures a fan of floor. Pounce identifies one long locked
	// shuttle leg; two consecutive Pounces are distinct when their Start changes.
	KingHew   KingAction = "king_hew"
	KingBash  KingAction = "king_bash"
	HuntMark  KingAction = "hunt_mark"
	Pounce    KingAction = "pounce"
	KingLeap  KingAction = "king_leap"
	Shockwave KingAction = "shockwave"
	Roar      KingAction = "roar"
	Hook      KingAction = "hook"
	Pull      KingAction = "pull"
	Brace     KingAction = "brace"
	Shoulder  KingAction = "shoulder"
	Ritual    KingAction = "ritual"
	Recover   KingAction = "recover"
	Exposed   KingAction = "exposed"
)

type KingWave struct {
	Origin, Direction Vec2
	Length, Distance  float32
}

// Ground geometry is anchored at the original slam even after the boss leaves.
type KingFracture struct {
	Origin, Direction Vec2
	Contact           uint64
}

// Exact pose at the one-time interruption; cleared when the roar ends.
type KingInterrupted struct {
	Action, LastAction  KingAction
	Start, End, Contact uint64
	SwingSide           int8
}

// Ground contact of the leap, retained independently of the current lane.
type KingImpact struct {
	Origin, Direction Vec2
	Contact           uint64
}

type KingState struct {
	LeapImpact          *KingImpact      `json:",omitempty"`
	Interrupted         *KingInterrupted `json:",omitempty"`
	SwingSide           int8             `json:",omitempty"` // signed chirality, kept through the cut's follow-through
	Fracture            *KingFracture    `json:",omitempty"`
	RunOrigin           Vec2
	RunLength           float32 `json:",omitempty"` // whole locked leg; Length counts down
	Pass                uint32  `json:",omitempty"` // one-based shuttle leg, independent of snapshot cadence
	LastAction          KingAction
	Contact, PhaseStart uint64
	ID, Altar           EntityID
	Phase               int
	Action              KingAction
	Start, End          uint64
	Direction           Vec2
	Length              float32
	Wave                *KingWave
	Flanks              []KingWave `json:",omitempty"`
	Hooked              EntityID   `json:",omitempty"`
	Spawns              []Vec2
}

type TrainingState struct {
	LichPhase int `json:",omitempty"`
	Epoch     uint64
	Immortal  bool
	Boss      int
	Drop      Relic
	Rank      uint8
}

// LightPulse records resolved contacts, including the final tick of a zone.
// Positions are captured before displacement. IDs allow the reaction to follow the body.
type LightPulse struct {
	Skill        SkillID
	Owner        EntityID
	Tick         uint64
	Center       Vec2
	Allies, Foes []LightContact
	Grant        bool `json:",omitempty"`
}
type LightContact struct {
	ID EntityID
	At Vec2
}

// CryptKeyState is the shared campaign key, born only at Morgrave's
// genuine defeat. A collected key remains acknowledged for the whole run;
// it is never an inventory item or consumed by another player/reconnect.
type CryptKeyState struct {
	RoomID      RoomID
	Position    Vec2
	DropTick    uint64
	Collected   bool   `json:",omitempty"`
	CollectTick uint64 `json:",omitempty"`
}

type Snapshot struct {
	ActivePortals    uint8 `json:",omitempty"`
	Stats            *RunStats
	CryptKey         *CryptKeyState `json:",omitempty"`
	LightPulses      []LightPulse   `json:",omitempty"`
	SwarmTick        float64        `json:"-"` // Client-only clock shared with interpolated actor positions.
	Training         TrainingState
	FrameOffset      float32    `json:"-"` // Client-only seconds between snapshots.
	King             *KingState `json:",omitempty"`
	Lich             *LichState `json:",omitempty"`
	Thresholds       []Threshold
	Scenery          []Threshold
	Chests           []Chest
	Lure             *Chest
	Curse            Curse
	TraitAreas       []TraitArea
	Wave             WaveState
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
	CompletedClass   ClassID `json:",omitempty"` // Server-personalized proof of this run's eligible class completion.
}

// RewardOpen controls both the modal and input capture. An offer can be
// pending but suspended while a reconnected hero fights.
func (s Snapshot) RewardOpen(p PlayerState) bool {
	return s.WaitingHost == 0 && s.WaitingForReward && p.Offer.Token != 0 && !p.Dead && !s.Defeat && !s.Victory
}

type EventKind string

const (
	EventInfo           EventKind = "info"
	EventCombatStart    EventKind = "combat_start"
	EventCombatEnd      EventKind = "combat_end"
	EventDeath          EventKind = "death"
	EventRespawn        EventKind = "respawn"
	EventFountain       EventKind = "fountain"
	EventUpgradeOffer   EventKind = "upgrade_offer"
	EventRejected       EventKind = "rejected"
	EventVictory        EventKind = "victory"
	EventClassCompleted EventKind = "class_completed"
	EventDefeat         EventKind = "defeat"
)

type Event struct {
	RunID              uint64  `json:",omitempty"` // Stamped by server for personal class completion.
	CompletedClass     ClassID `json:",omitempty"`
	Kind               EventKind
	Text               string
	Tick               uint64
	PlayerID, TargetID EntityID
	RoomID             RoomID
}

const MaxParty = 3

type LobbySettings struct {
	ServerID string `json:",omitempty"`
	Mode     string
	Fixed    bool
	Seed     int64
}
type LobbyInfo struct {
	Endpoint     string `json:",omitempty"`
	ServerID     string `json:",omitempty"`
	Training     bool
	HasSeed      bool
	Seed         int64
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
	Settings LobbySettings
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
