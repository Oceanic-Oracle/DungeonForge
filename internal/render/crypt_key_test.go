package render

import (
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

type cryptKeyFixture struct {
	layout                                          *dungeon.Dungeon
	hidden, locked, dropped, collected, ready, open p.Snapshot
}

func cryptKeyCampaign(t *testing.T) cryptKeyFixture {
	t.Helper()
	g, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	w, err := simulation.NewWorldWithLayout(15, g.Layout)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.AddPlayer(1, "Ariadne", p.Ranger); err != nil {
		t.Fatal(err)
	}
	hero := w.Players[1]
	hero.InvulnerableUntil = 100
	var lich, morgrave *dungeon.Room
	for _, room := range w.Dungeon.Rooms {
		switch dungeon.BossArenaTheme(room) {
		case p.Lich:
			lich = room
		case p.Morgrave:
			morgrave = room
		}
	}
	if lich == nil || morgrave == nil {
		t.Fatal("missing campaign bosses")
	}
	approachGate := func(room *dungeon.Room) (*dungeon.Room, *dungeon.Door) {
		for _, edge := range w.Dungeon.Neighbors(room.ID) {
			n := w.Dungeon.Room(edge.To)
			if n.Role != dungeon.RoleAltar {
				return n, w.Dungeon.Doors[edge.Exit]
			}
		}
		t.Fatal("missing predecessor", room.ID)
		return nil, nil
	}
	lichApproach, lichGate := approachGate(lich)
	morgraveApproach, morgraveGate := approachGate(morgrave)
	get := func() p.Snapshot { s := w.Snapshot(); s.RunID = 1; return s }
	fixture := cryptKeyFixture{hidden: get()}
	// Explore and clear the Lich predecessor, without collecting the key.
	lichApproach.Visited, lichApproach.State = true, dungeon.RoomCleared
	w.Dungeon.SetCampaignBossLocks()
	hero.Position = lichGate.Position.Sub(lichGate.Inward.Mul(2.4))
	hero.RoomID = w.Dungeon.FindRoom(hero.Position)
	fixture.locked = get()
	if !lichGate.KeySealed() || !lichGate.Blocked() || lich.Visited {
		t.Fatal("expected sealed crypt even after clear")
	}
	// Activate an actual campaign knight; accelerate only the HP for this
	// visual fixture, then use a real ranged attack to resolve lethal hit.
	morgraveApproach.Visited, morgraveApproach.State = true, dungeon.RoomCleared
	w.Dungeon.SetCampaignBossLocks()
	hero.Position = morgraveGate.Position.Add(morgraveGate.Inward.Mul(2))
	hero.RoomID = morgrave.ID
	w.Step(config.FixedDelta)
	s := get()
	if !morgrave.Visited || s.King == nil || morgrave.State != dungeon.RoomActive {
		t.Fatal("real encounter activation failed")
	}
	boss := w.Enemies[s.King.ID]
	boss.Position = morgrave.Bounds.Center()
	boss.HP = 1
	hero.Position = boss.Position.Add(p.Vec2{X: -4})
	hero.RoomID = morgrave.ID
	aim := boss.Position.Sub(hero.Position)
	if err = w.ApplyInput(1, p.Input{Sequence: 1, Aim: aim}); err != nil {
		t.Fatal(err)
	}
	if err = w.ApplyAction(1, p.Action{Kind: p.ActionAttack, Sequence: 1}); err != nil {
		t.Fatal(err)
	}
	for range 90 {
		w.Step(config.FixedDelta)
		if w.Enemies[boss.ID].Dead {
			break
		}
	}
	s = get()
	if s.CryptKey == nil || s.CryptKey.Collected || !boss.Dead || morgrave.State != dungeon.RoomCleared || w.Victory {
		t.Fatalf("no real uncollected key after attack: key=%+v dead=%v room=%s victory=%v", s.CryptKey, boss.Dead, morgrave.State, w.Victory)
	}
	// Keep the camera close for a readable settled key without collecting
	// prematurely; this is only a fixture position, not a game rule.
	hero.Position = s.CryptKey.Position.Add(p.Vec2{X: -3})
	hero.RoomID = morgrave.ID
	for range 24 {
		w.Step(config.FixedDelta)
	}
	fixture.dropped = get()
	if fixture.dropped.CryptKey == nil || fixture.dropped.CryptKey.Collected {
		t.Fatal("key disappeared before approach")
	}
	// Actual movement inputs, no interaction key or fabricated key state.
	for i := 0; i < 100; i++ {
		dir := fixture.dropped.CryptKey.Position.Sub(hero.Position).Normalize()
		if err = w.ApplyInput(1, p.Input{Sequence: uint32(2 + i), Move: dir, Aim: dir}); err != nil {
			t.Fatal(err)
		}
		w.Step(config.FixedDelta)
		if get().CryptKey.Collected {
			break
		}
	}
	fixture.collected = get()
	if !fixture.collected.CryptKey.Collected || !lichGate.KeySealed() || !lichGate.Blocked() {
		t.Fatal("pickup must keep the crypt sealed")
	}
	hero.Position = lichGate.Position.Sub(lichGate.Inward.Mul(2.4))
	hero.RoomID = w.Dungeon.FindRoom(hero.Position)
	fixture.ready = get()
	if interactionCandidate(fixture.ready, fixture.ready.Players[0]) != p.ActionOpenCrypt {
		t.Fatal("missing crypt interaction")
	}
	if err := w.ApplyAction(hero.ID, p.Action{Kind: p.ActionOpenCrypt, Sequence: hero.LastActionSequence + 1}); err != nil {
		t.Fatal(err)
	}
	fixture.open = get()
	if fixture.open.Players[0].CanOpenCrypt || lichGate.Blocked() {
		t.Fatal("key prompt after opening")
	}
	layout, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	fixture.layout = layout
	return fixture
}

func TestCryptKeyPresentationState(t *testing.T) {
	f := cryptKeyCampaign(t)
	r := Renderer{dungeon: f.layout}
	for _, s := range []p.Snapshot{f.hidden, f.locked, f.collected, f.open} {
		if _, ok := droppedCryptKey(s); ok {
			t.Fatal("phantom dropped key", s.Tick)
		}
	}
	if cryptKeyCollected(f.hidden) || cryptKeyCollected(f.locked) || cryptKeyCollected(f.dropped) || !cryptKeyCollected(f.collected) || !cryptKeyCollected(f.open) {
		t.Fatal("incorrect shared possession status")
	}
	key, ok := droppedCryptKey(f.dropped)
	if !ok || key.RoomID == "" || f.dropped.Players[0].RoomID != key.RoomID {
		t.Fatal("dropped key hidden", key)
	}
	r.updateRoomLighting(f.dropped)
	if !cryptKeyPickupNear(f.dropped, f.dropped.Players[0], r.dungeon) {
		t.Fatal("near genuine drop has no hint")
	}
	unseen := f.dropped
	unseen.Rooms = append([]p.RoomState(nil), unseen.Rooms...)
	for i := range unseen.Rooms {
		if unseen.Rooms[i].ID == key.RoomID {
			unseen.Rooms[i].Visited = false
		}
	}
	if _, ok = droppedCryptKey(unseen); ok {
		t.Fatal("revealed undiscovered key location")
	}
	h := f.dropped.Players[0]
	h.Dead = true
	if cryptKeyPickupNear(f.dropped, h, r.dungeon) {
		t.Fatal("dead player pickup cue")
	}
	h.Dead = false
	h.RoomID = "other"
	if cryptKeyPickupNear(f.dropped, h, r.dungeon) {
		t.Fatal("wrong room pickup cue")
	}
	h = f.dropped.Players[0]
	h.Position = key.Position.Add(p.Vec2{X: 22})
	if cryptKeyPickupNear(f.dropped, h, r.dungeon) {
		t.Fatal("far key cue")
	}
	r.updateRoomLighting(f.locked)
	gate, ok := nearbyCryptGate(f.locked, f.locked.Players[0], r.dungeon, r.exploration)
	if !ok || !gate.KeyLocked {
		t.Fatal("nearby actual gate not recognized", gate)
	}
	r.updateRoomLighting(f.hidden)
	if _, ok = nearbyCryptGate(f.hidden, f.locked.Players[0], r.dungeon, r.exploration); ok {
		t.Fatal("undiscovered gate cue")
	}
	r.updateRoomLighting(f.open)
	if _, ok = nearbyCryptGate(f.open, f.open.Players[0], r.dungeon, r.exploration); ok {
		t.Fatal("stale cue after collection")
	}
	// A co-op recipient or a reconnect sample cannot interpolate a second
	// key back into the room while the previous actor positions are buffered.
	i := view.NewInterpolator()
	epoch := time.Unix(100, 0)
	i.Add(f.dropped, epoch)
	i.Add(f.collected, epoch.Add(time.Second))
	s := i.Sample(1, epoch.Add(time.Second))
	if _, ok = droppedCryptKey(s); ok || !cryptKeyCollected(s) {
		t.Fatal("buffered collection regressed")
	}
	training := f.dropped
	training.Training.Epoch = 1
	if _, ok = droppedCryptKey(training); ok || cryptKeyCollected(training) {
		t.Fatal("campaign key leaked into training")
	}
}

func TestCampaignCryptKeyFrames47d(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" || os.Getenv("DUNGEONFORGE_CRYPT_KEY") != "1" {
		t.Skip("requires GPU preview flag")
	}
	f := cryptKeyCampaign(t)
	for _, size := range [][2]int{{800, 540}, {1280, 720}} {
		for _, language := range []string{"ru", "en"} {
			t.Run(fmt.Sprintf("%dx%d-%s", size[0], size[1], language), func(t *testing.T) {
				runtime.LockOSThread()
				defer runtime.UnlockOSThread()
				rl.SetConfigFlags(rl.FlagWindowHidden)
				bindTestWindow(rl.InitWindow, size[0], size[1])
				defer rl.CloseWindow()
				defer LoadUIFont()()
				defer CloseUI()
				SetLanguage(language)
				defer SetLanguage("en")
				r := New(Options{Renderer: "3d", AssetRoot: "../../assets/stylized"})
				defer r.Close()
				if err := r.ActorLoadError(); err != nil {
					t.Fatal("3D models unavailable", err)
				}
				r.InstallMap(1, f.layout)
				r.Run.Mode, r.Run.Seed = "maze", 15
				r.distance = 14
				for _, state := range []struct {
					name string
					s    p.Snapshot
				}{{"locked-gate", f.locked}, {"world-drop", f.dropped}, {"collected", f.collected}, {"open-gate", f.open}} {
					for range 2 {
						r.cameraInitialized = false
						r.UpdateCamera(state.s, 1, 1)
						hero, _ := LocalPlayer(state.s, 1)
						r.Draw(state.s, 1, hero.Position, nil, func() {
							capture47aMenu(t, fmt.Sprintf("crypt-key-%s-%d-%s-%s", language, size[0], r.Mode(), state.name))
						}, "")
						r.ToggleMode("")
					}
				}
			})
		}
	}
}
