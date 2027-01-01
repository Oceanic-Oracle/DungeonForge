package render

import (
	"dungeonforge/internal/render/view"
	rl "github.com/gen2brain/raylib-go/raylib"
	"os"
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
)

// The server accepts actions between publications, before advancing its tick.
// A real instantaneous contact can therefore first appear in the next packet
// with exactly the tick of the preceding, already-rendered packet.
func TestSoundInstantContactAfterPublication(t *testing.T) {
	w, err := simulation.NewWorldWithLayout(42, dungeon.TrainingLayout(42))
	if err != nil {
		t.Fatal(err)
	}
	if err = w.AddPlayer(1, "guardian", p.Guardian); err != nil {
		t.Fatal(err)
	}
	h := w.Players[1]
	h.Position = p.Vec2{}
	h.RoomID = "hub"
	h.Skills[p.SlotQ] = p.Cleave
	h.Aim = p.Vec2{X: 1}
	e := &simulation.Enemy{ID: 91, Kind: p.SkeletonWarrior, RoomID: "hub", HP: 900, MaxHP: 900, Radius: .45, Position: p.Vec2{X: 2}, Aim: h.Position, State: "stunned", StateLeft: 5}
	w.Enemies[e.ID] = e
	for range p.SnapshotEvery {
		w.Step(config.FixedDelta)
	}
	before := w.Snapshot()
	if len(before.Hits) != 0 {
		t.Fatal("fixture already has a contact")
	}
	if err = w.ApplyAction(1, p.Action{Kind: p.ActionAbility, Sequence: 1, Slot: p.SlotQ, HasAim: true, AimPoint: e.Position}); err != nil {
		t.Fatal(err)
	}
	atContact := w.Snapshot()
	if len(atContact.Hits) != 1 || atContact.Hits[0].Tick != before.Tick || atContact.Hits[0].Sword != nil || atContact.Hits[0].Damage <= 0 || e.HP >= 900 {
		t.Fatalf("normal Cleave did not produce the expected real same-tick contact: %+v", atContact.Hits)
	}
	advance := func() p.Snapshot {
		for range p.SnapshotEvery {
			w.Step(config.FixedDelta)
		}
		return w.Snapshot()
	}
	after, loss, stale := advance(), advance(), advance()
	if len(after.Hits) != 1 || after.Hits[0].ID != atContact.Hits[0].ID {
		t.Fatal("published contact identity changed")
	}
	for _, tc := range []struct {
		name            string
		baseline, first p.Snapshot
		want            int
	}{
		{"next packet", before, after, 1},
		{"one packet lost", before, loss, 1},
		{"stale burst", before, stale, 0},
		{"reconnect baseline", atContact, after, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var a actionSounds
			a.join(tc.baseline)
			contacts := 0
			emit := func(c actionCue) {
				if c.id == "metal" {
					contacts++
				}
			}
			a.observe(tc.first, emit)
			a.observe(tc.first, emit)
			a.observe(tc.baseline, emit)
			a.observe(stale, emit)
			if contacts != tc.want {
				t.Fatalf("got %d contact sounds, want %d", contacts, tc.want)
			}
		})
	}
	t.Run("native playback", func(t *testing.T) {
		if os.Getenv("DUNGEONFORGE_AUDIO_TEST") != "1" {
			t.Skip("requires audio device")
		}
		var r Renderer
		r.EnableAudio(40)
		defer r.rats.close()
		defer r.ambience.close()
		defer r.sound.close()
		defer r.melee.close()
		if !rl.IsAudioDeviceReady() || !r.melee.loaded {
			t.Fatal("audio device failed")
		}
		rl.SetMasterVolume(0)
		r.sound.events.join(before)
		// Use the ordinary presentation path, including the native playback voice.
		v := view.NewInterpolator()
		now := time.Now()
		v.Add(before, now)
		v.Add(after, now.Add(time.Second/15))
		sample := v.Sample(1, now.Add(time.Second/15+time.Millisecond*20))
		r.playActions(sample, h.Position, p.Vec2{X: 1})
		if r.sound.plays["metal"] != 1 || !rl.IsSoundPlaying(r.melee.sounds[metalSound][0]) {
			t.Fatal("new contact did not reach native voice")
		}
		r.playActions(sample, h.Position, p.Vec2{X: 1})
		if r.sound.plays["metal"] != 1 {
			t.Fatal("duplicate native contact")
		}
		r.sound.stop()
		r.melee.stop()
		r.sound.events.join(after)
		r.playActions(loss, h.Position, p.Vec2{X: 1})
		if r.sound.plays["metal"] != 0 || rl.IsSoundPlaying(r.melee.sounds[metalSound][0]) {
			t.Fatal("old contact replayed on reconnect")
		}
	})

}
