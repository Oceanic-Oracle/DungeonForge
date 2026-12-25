package protocol

// LichAction identifies a server-owned cast, never a client damage prediction.
type LichAction string

const (
	LichIdle       LichAction = "lich_idle"
	LichIntro      LichAction = "lich_intro"
	LichVolley     LichAction = "lich_volley"
	LichCurse      LichAction = "lich_curse"
	LichTeleport   LichAction = "lich_teleport"
	LichSummon     LichAction = "lich_summon"
	LichCrystals   LichAction = "lich_crystals"
	LichDrain      LichAction = "lich_drain"
	LichRaise      LichAction = "lich_raise"
	LichPrisonCast LichAction = "lich_prison_cast"
	LichReap       LichAction = "lich_reap"
	LichCollapse   LichAction = "lich_collapse"
	LichGrasp      LichAction = "lich_grasp"
	LichThread     LichAction = "lich_thread"
	LichGlide      LichAction = "lich_glide"
	LichRecover    LichAction = "lich_recover"
)

// LichZone persists independently of the cast that created it. Impact is
// the authoritative activation tick; End bounds its presentation/lifetime.
type LichZone struct {
	Kind               LichAction
	Position           Vec2
	Radius             float32
	Start, End, Impact uint64
}

// LichHandState is a locked path and physical travel window for the
// conjured hand. Release/Finish are the inclusive contact window; End
// terminates the remaining harmless presentation.
type LichHandState struct {
	Origin, Target              Vec2
	Start, Release, Finish, End uint64
}

// LichThreadState identifies the actual breakable anchor and its active
// tether window. Position is the locked summoning point before it spawns.
type LichThreadState struct {
	Anchor             EntityID
	Position           Vec2
	Start, Active, End uint64
}

type LichState struct {
	ID                  EntityID
	Phase               int
	Action, LastAction  LichAction
	Start, End, Contact uint64
	PhaseStart          uint64
	// Materialization is a one-time stamped room entrance, retained for
	// clients joining/reconnecting after the reveal.
	IntroStart, IntroEnd      uint64 `json:",omitempty"`
	PrisonLock                uint64 `json:",omitempty"`
	Origin, Target, Direction Vec2
	TargetID                  EntityID
	Zones                     []LichZone       `json:",omitempty"`
	Immune                    bool             `json:",omitempty"`
	Summons                   []EntityID       `json:",omitempty"`
	Hand                      *LichHandState   `json:",omitempty"`
	Hands                     []LichHandState  `json:",omitempty"`
	Thread                    *LichThreadState `json:",omitempty"`
}
