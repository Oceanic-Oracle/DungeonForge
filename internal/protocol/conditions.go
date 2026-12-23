package protocol

// Condition indices are part of the snapshot format.
type Condition uint8

const (
	Slow Condition = iota
	Root
	Stun
	Fear
	Silence
	Weakness
	Infection
	ControlImmunity
	ConditionCount
)

// Timers cover [Start, End) in simulation ticks. Source 0 denotes the environment.
type ConditionTimer struct {
	Source     EntityID
	Start, End uint64
}

type Conditions [ConditionCount]ConditionTimer

func (c *Conditions) Active(kind Condition, tick uint64) bool {
	return c != nil && c[kind].Start <= tick && tick < c[kind].End
}

func (c *Conditions) Until(kind Condition) float32 {
	if c == nil {
		return 0
	}
	return float32(c[kind].End) / TickRate
}
