package render

import (
	"strings"
	"testing"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func TestHordeHUDPublicActivityOnly(t *testing.T) {
	old := russian
	defer func() { russian = old }()
	s := p.Snapshot{Tick: 100, Rooms: []p.RoomState{{ID: "h", Name: "Орда", Visited: true, State: "active", EnemiesLeft: 3}}, Wave: p.WaveState{RoomID: "h", Number: 2, Phase: p.WaveActive, Total: 7, NextTick: 99999}}
	for _, ru := range []bool{false, true} {
		russian = ru
		check := func(warning bool, title, line string) {
			t.Helper()
			got, ok := hordeHUD(s, "h")
			if !ok || got.warning != warning || !strings.Contains(got.title, title) || !strings.Contains(got.line, line) || strings.Contains(got.title, "7") || strings.Contains(got.line, "99999") {
				t.Fatalf("horde status: %+v; got %v", got, ok)
			}
		}
		check(false, altarText("Wave 2", "Волна 2"), "3")
		s.Enemies = []p.EnemyState{{RoomID: "h", State: p.Emerging}}
		check(true, altarText("Wave 2", "Волна 2"), altarText("Reinforcements", "Подкрепление"))
		s.Enemies = []p.EnemyState{{RoomID: "other", State: p.Emerging}}
		check(false, altarText("Wave 2", "Волна 2"), "3")
		s.Wave.Phase = p.WavePause
		check(true, altarText("Wave 2", "Волна 2"), altarText("incoming", "Готовьтесь"))
		s.Wave.Phase = p.WaveComplete
		s.Rooms[0].State = "cleared"
		check(false, altarText("Wave 2", "Волна 2"), altarText("cleared", "отбиты"))
		s.Rooms[0].Visited = false
		if _, ok := hordeHUD(s, "h"); ok {
			t.Fatal("unvisited encounter")
		}
		s.Rooms[0].Visited = true
		s.Rooms[0].State = "active"
		s.Wave.Phase = p.WaveActive
		if _, ok := hordeHUD(s, "other"); ok {
			t.Fatal("other room")
		}
	}
}

func TestCombatToastOnlyForRelevantClass(t *testing.T) {
	old := russian
	defer func() { russian = old }()
	for _, ru := range []bool{false, true} {
		russian = ru
		for _, msg := range []string{"Room cleared. Cleric recovers up to 2 ordinary cells.", "Room cleared. Cleric recovers 1 ordinary cell."} {
			for _, class := range []p.ClassID{p.Ranger, p.Guardian} {
				if got := playerRunNotice(msg, class); got != altarText("Room cleared.", "Комната зачищена.") {
					t.Fatal(got)
				}
			}
			if got := playerRunNotice(msg, p.Cleric); got != Text(msg) {
				t.Fatalf("cleric toast: %q", got)
			}
		}
	}
}

func TestCampaignHordeHUDOnInstalledPublicMap(t *testing.T) {
	g, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	serverMap, err := g.Layout.NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	clientMap, err := serverMap.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	if clientMap.IsMaze() {
		t.Fatal("fixture no longer models the privacy-stripped map")
	}
	var room p.RoomID
	for _, hall := range serverMap.Rooms {
		if len(hall.Waves) > 0 {
			room = hall.ID
			break
		}
	}
	if room == "" {
		t.Fatal("missing campaign horde")
	}
	s := p.Snapshot{Wave: p.WaveState{RoomID: room, Number: 2, Phase: p.WavePause}, Rooms: []p.RoomState{{ID: room, Visited: true, State: "active"}}}
	r := Renderer{Run: p.Welcome{Mode: "maze"}, dungeon: clientMap}
	if got, ok := r.campaignHordeHUD(s, room); !ok || !got.warning {
		t.Fatal("campaign HUD missing on public client map", got)
	}
	r.Run.Mode = "training"
	if _, ok := r.campaignHordeHUD(s, room); ok {
		t.Fatal("changed polygon/legacy presentation")
	}
}
