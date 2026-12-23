package protocol

type PassiveID string
type Passive struct {
	ID    PassiveID
	Level int
}
type AwakeningChoice struct {
	Hero     EntityID
	Class    ClassID
	Room     RoomID
	Revision int
	ID       PassiveID
}
type Awakening struct {
	Current Passive
	// A zero limit means no counter is available, including on older servers.
	Charges, ChargeLimit uint8
	Used                 [3]RoomID
	Offer                AwakeningChoice
	Options              [3]Passive
}
