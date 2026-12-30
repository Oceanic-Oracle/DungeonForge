package render

import (
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestMimicRewardAppearsOnce(t *testing.T) {
	now := 1.0
	c := chestArt{clock: func() float64 { return now }}
	var voices ratChorus
	h := p.PlayerState{RoomID: "a"}
	chest := p.Snapshot{Chests: []p.Chest{{Room: "a"}}}
	c.observe(chest, h, &voices)
	c.observe(p.Snapshot{Enemies: []p.EnemyState{{Kind: p.Mimic, RoomID: "a"}}}, h, &voices)
	now = 4
	c.observe(chest, h, &voices)
	now += .125
	c.observe(chest, h, &voices)
	if age, ok := c.age("a", now); !ok || age != .125 {
		t.Fatal(age, ok)
	}
}
