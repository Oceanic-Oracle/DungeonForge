package render

import (
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func lichIntroSoundScene() (p.Snapshot, p.PlayerState) {
	e := p.EnemyState{ID: 5, Kind: p.Lich, RoomID: "crypt", Position: p.Vec2{X: 5}}
	k := p.LichState{ID: e.ID, Action: p.LichIntro, IntroStart: 100, IntroEnd: 100 + config.LichIntroTicks}
	return p.Snapshot{Tick: 103, SwarmTick: 100, RunID: 1, Lich: &k, Enemies: []p.EnemyState{e}}, p.PlayerState{RoomID: e.RoomID}
}

func TestLichIntroSoundClock(t *testing.T) {
	s, h := lichIntroSoundScene()
	var state lichIntroAudio
	for _, step := range []struct {
		tick float64
		want cueID
	}{
		{99.9, ""}, {100, lichWindCue}, {100, ""}, {140, ""}, {142, lichChargeCue},
		{172.95, ""}, {172.97, lichBurstCue}, {171, ""}, {173, ""}, {196, ""},
	} {
		got := state.advance(step.tick, s.Lich)
		if got == nil && step.want != "" || got != nil && got.id != step.want {
			t.Fatalf("tick %v: got %v, want %q", step.tick, got, step.want)
		}
	}
	state = lichIntroAudio{}
	if state.advance(165, s.Lich) != nil || state.advance(173, s.Lich) != &lichIntroCues[2] {
		t.Fatal("late join replayed the charge or missed the burst")
	}
	var a gameAudio
	for epoch := uint64(1); epoch <= 2; epoch++ {
		s.Training.Epoch = epoch
		for _, tick := range []float64{100, 142, 173} {
			s.SwarmTick = tick
			a.updateLichIntro(s, h, p.Vec2{})
			if tick == 100 && a.lichIntro.next != 1 {
				t.Fatal("training restart missed wind")
			}
		}
		if a.lichIntro.next != 3 {
			t.Fatal("missing intro phase")
		}
	}
	a.stop()
	if a.lichIntro.next != 0 {
		t.Fatal("intro persisted across session reset")
	}
}
