package render

import (
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestLichPrisonNetIsPresentationOnly(t *testing.T) {
	c := &p.Conditions{}
	c[p.Root] = p.ConditionTimer{Source: 5, Start: 20, End: 110}
	h := p.PlayerState{RoomID: "lich", RootedUntil: 110. / 30, Conditions: c}
	s := p.Snapshot{Tick: 40, Enemies: []p.EnemyState{{Kind: p.LichPrison, ID: 5, RoomID: "lich"}}}
	if x := withoutPrisonNet(s, h); x.RootedUntil != 0 || !x.Conditions.Active(p.Root, 40) {
		t.Fatal("cage still draws net or altered root condition")
	}
	if h.RootedUntil == 0 {
		t.Fatal("changed original hero")
	}
	s.Enemies[0].Kind = p.SkeletonArcher
	if x := withoutPrisonNet(s, h); x.RootedUntil != h.RootedUntil {
		t.Fatal("ordinary snare disappeared")
	}
	s.Enemies[0].Kind = p.LichPrison
	s.Enemies[0].Dead = true
	if lichPrisonRoot(s, h) {
		t.Fatal("dead cage")
	}
}
