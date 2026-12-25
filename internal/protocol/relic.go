package protocol

type Relic uint8

const (
	Feather Relic = iota + 1
	Cloak
	Sundial
	Fang
	StoneSeal
	AmberVessel
	WindSpurs
	HunterTip
	RelicCount
)

// DismantleChestChoice converts only the offered find, never an owned copy.
const DismantleChestChoice = -2

type RelicDrop struct {
	Dismantled     bool `json:",omitempty"`
	ShardDelta     int  // Positive for dismantling and duplicates, negative for purchases.
	Room           RoomID
	Kind           Relic
	Rank, Previous uint8
	Equipped       bool
}

type Chest struct {
	Room     RoomID
	Position Vec2
	// Shared physical lid state; personal eligibility remains in Relics.
	Opened bool `json:",omitempty"`
}

type Relics struct {
	Nearby     RelicDrop
	OfferToken uint64
	Shards     int
	LastTick   uint64
	Locked     bool
	Slots      [3]Relic
	Best       [RelicCount]uint8
	History    []RelicDrop
	Revision   uint32
}

func (r *Relics) Complete() bool {
	for _, rank := range r.Best[Feather:] {
		if rank != 3 {
			return false
		}
	}
	return true
}
