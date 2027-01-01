package render

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"slices"
	"testing"
	"time"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestMeleeSamples(t *testing.T) {
	var previous []byte
	for _, name := range meleeNames {
		for i := 0; i < 2; i++ {
			path := fmt.Sprintf("audio/%s%d.wav", name, i)
			b, err := meleeFiles.ReadFile(path)
			if err != nil || len(b) < 44 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" ||
				binary.LittleEndian.Uint32(b[24:]) != sampleRate || binary.LittleEndian.Uint16(b[22:]) != 1 ||
				binary.LittleEndian.Uint16(b[34:]) != 16 || int(binary.LittleEndian.Uint32(b[40:])) != len(b)-44 {
				t.Fatalf("invalid PCM: %s (%v)", path, err)
			}
			if bytes.Equal(previous, b) {
				t.Fatal("duplicate", path)
			}
			previous = b
			peak := 0
			for j := 44; j < len(b); j += 2 {
				v := int(int16(binary.LittleEndian.Uint16(b[j:])))
				peak = max(peak, v, -v)
			}
			if peak < 1000 || peak >= 32767 || binary.LittleEndian.Uint16(b[len(b)-2:]) != 0 {
				t.Fatalf("%s: silence, clipping or abrupt end, peak %d", path, peak)
			}
		}
	}
}

func TestMeleeMissAndChain(t *testing.T) {
	var timeline meleeTimeline
	var heard []meleeSound
	play := func(c meleeCue) { heard = append(heard, c.kind) }
	s := p.Snapshot{Tick: 100, Players: []p.PlayerState{{ID: 7, Class: p.Guardian, AttackPending: true}},
		Enemies: []p.EnemyState{{ID: 12, Kind: p.SkeletonWarrior}, {ID: 13, Kind: p.SkeletonCleric}}}
	timeline.join(s)
	for step, duration := range []int{15, 17, 21} {
		h := &s.Players[0]
		h.SwordStep = uint8(step + 1)
		h.AttackDuration = float32(duration) / p.TickRate
		for frame := 1; frame <= duration; frame++ {
			s.Tick++
			h.AttackStateLeft = float32(duration-frame) / p.TickRate
			if step != 0 && frame == []int{9, 11, 13}[step] {
				s.Hits = append(s.Hits, p.HitEffect{ID: p.EntityID(50 + step), TargetID: p.EntityID(11 + step), Tick: s.Tick,
					Sword: &p.SwordContact{Owner: 7, Step: h.SwordStep, Kill: step == 2}})
			}
			if s.Tick%p.SnapshotEvery == 0 {
				for i := 0; i < 4; i++ {
					timeline.observe(s, p.Vec2{}, p.Vec2{}, play)
				}
			}
		}
	}
	want := []meleeSound{guardianAirSound, guardianAirSound, metalSound, guardianHeavyAirSound, thirdSound, boneSound}
	if !slices.Equal(heard, want) {
		t.Fatalf("got %v, want %v", heard, want)
	}
}

func TestMeleeCrowdAndReconnect(t *testing.T) {
	var r Renderer
	r.ResetSession()
	s := p.Snapshot{Tick: 100, Enemies: []p.EnemyState{{ID: 1, Kind: p.Morgrave}, {ID: 2, Kind: p.BoneRat}}}
	s.Training.Epoch = 1
	r.AddSnapshot(s)
	s.Tick += 2
	for i := 0; i < 60; i++ {
		s.Hits = append(s.Hits, p.HitEffect{ID: p.EntityID(300 - i), TargetID: p.EntityID(1 + i%3), Tick: 101,
			Sword: &p.SwordContact{Owner: 7, Step: 3}})
	}
	var heard []meleeSound
	observe := func() {
		r.AddSnapshot(s)
		r.melee.timeline.observe(r.Latest(), p.Vec2{}, p.Vec2{}, func(c meleeCue) { heard = append(heard, c.kind) })
	}
	observe()
	s.Tick += 2
	s.Hits[0].Tick = s.Tick // Even a changed timestamp must not replay the same ID.
	observe()
	r.ResetSession()
	observe()
	s.Tick += 2
	observe()
	if !slices.Equal(heard, []meleeSound{thirdSound, metalSound, fleshSound}) {
		t.Fatal("duplicate or unbounded group", heard)
	}
	s.Training.Epoch++
	s.Tick = 0
	s.Hits = nil
	observe()
	s.Tick = 2
	s.Hits = []p.HitEffect{{ID: 5, Tick: 1, Low: true, Sword: &p.SwordContact{Owner: 8, Step: 1}}}
	observe()
	if len(heard) != 4 || heard[3] != fleshSound {
		t.Fatal("new epoch", heard)
	}
}

func TestMeleeListenersAndVariants(t *testing.T) {
	var near, far meleeTimeline
	s := p.Snapshot{}
	near.join(s)
	far.join(s)
	var a, b []meleeCue
	for i := 1; i <= 16; i++ {
		s.Tick += 20
		s.Hits = []p.HitEffect{{ID: p.EntityID(i), Tick: s.Tick, Position: p.Vec2{X: 1}, Sword: &p.SwordContact{Step: 1}}}
		near.observe(s, p.Vec2{}, p.Vec2{X: 1}, func(c meleeCue) { a = append(a, c) })
		far.observe(s, p.Vec2{X: 10}, p.Vec2{X: 1}, func(c meleeCue) { b = append(b, c) })
	}
	if len(a) != 16 || len(b) != 16 {
		t.Fatal(len(a), len(b))
	}
	var varied bool
	for i, c := range a {
		if c.variant != b[i].variant || c.gain <= b[i].gain || c.pan >= .5 || b[i].pan <= .5 {
			t.Fatal(c, b[i])
		}
		varied = varied || (c.variant != a[0].variant && math.Abs(float64(c.gain-a[0].gain)) > .001)
	}
	if !varied {
		t.Fatal("unvaried sample or gain")
	}
	s.Tick += 10
	s.Hits = []p.HitEffect{
		{ID: 21, Tick: s.Tick, Position: p.Vec2{X: 20}, Sword: &p.SwordContact{}},
		{ID: 22, Tick: s.Tick - 8, Sword: &p.SwordContact{}},
		{ID: 23, Tick: s.Tick},
	}
	near.observe(s, p.Vec2{}, p.Vec2{}, func(c meleeCue) { t.Fatal("distant, stale or not a sword", c) })
}

func TestMeleeMuted(t *testing.T) {
	var r Renderer
	r.EnableAudio(0)
	r.ambience.update(p.Snapshot{RunID: 1})
	r.melee.play(meleeCue{})
	r.melee.stop()
	r.melee.close()
	if r.melee.loaded || r.rats[0].samples != nil || r.ambience.mix != nil || r.ambience.streams[0].Buffer != nil || r.ambience.buffers != nil {
		t.Fatal("muted audio initialized")
	}
}

func TestMeleeDevice(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_AUDIO_TEST") != "1" {
		t.Skip("requires audio device")
	}
	var r Renderer
	r.EnableAudio(40)
	defer r.rats.close()
	defer r.ambience.close()
	defer r.sound.close()
	defer r.melee.close()
	if !rl.IsAudioDeviceReady() {
		t.Fatal("requested audio test but device did not stay open after initialization")
	}
	if !r.melee.loaded || math.Abs(float64(rl.GetMasterVolume()-.4)) > .001 {
		t.Fatal("audio initialization")
	}
	rl.SetMasterVolume(0)
	intro, listener := lichIntroSoundScene()
	for i, tick := range []float64{100, 142, 173} {
		intro.SwarmTick = tick
		r.sound.updateLichIntro(intro, listener, p.Vec2{X: 1})
		id := lichIntroCues[i].id
		if sound, ok := r.sound.sounds[id]; !ok || !rl.IsSoundPlaying(sound) {
			t.Fatalf("silent Lich intro at tick %v (%s)", tick, id)
		}
	}
	intro.Lich = nil
	r.sound.updateLichIntro(intro, listener, p.Vec2{})
	for _, cue := range lichIntroCues {
		if rl.IsSoundPlaying(r.sound.sounds[cue.id]) {
			t.Fatalf("lingering %s after leaving the arena", cue.id)
		}
	}
	r.sound.updateScrape(kingScrape{speed: 1}, p.Vec2{}, p.Vec2{X: 1})
	if sound, ok := r.sound.sounds[scrapeCue]; !ok || !rl.IsSoundPlaying(sound) {
		t.Fatal("moving sword silent")
	}
	r.sound.updateScrape(kingScrape{}, p.Vec2{}, p.Vec2{X: 1})
	if rl.IsSoundPlaying(r.sound.sounds[scrapeCue]) {
		t.Fatal("sword scrape continued after stop")
	}
	for _, ids := range config.UpgradeableSkills {
		for _, id := range ids {
			if _, ok := r.sound.sounds[cueID(id)]; !ok {
				t.Fatalf("missing effect for %s", id)
			}
		}
	}
	staging := r.ambience.buffers
	if staging == nil {
		t.Fatal("enabled stereo device has no PCM staging memory")
	}
	r.FrontAudio()
	if r.ambience.mix == nil || !r.ambience.front {
		t.Fatal("menu ambience missing")
	}
	r.sound.play(anvilCue, .5, .5, 1)
	if !rl.IsSoundPlaying(r.sound.sounds[anvilCue]) {
		t.Fatal("anvil silent")
	}
	r.sound.play(cueID(p.Heal), .5, .5, 1)
	if !rl.IsSoundPlaying(r.sound.sounds[cueID(p.Heal)]) {
		t.Fatal("ability silent")
	}
	s := p.Snapshot{RunID: 42}
	r.ambience.update(s)
	if r.ambience.mix == nil {
		t.Fatal("dungeon ambience did not initialize")
	}
	start := r.ambience.mix.next
	for range 24 {
		time.Sleep(10 * time.Millisecond)
		r.ambience.update(s)
	}
	if r.ambience.mix.next >= start {
		t.Fatal("audio device did not consume ambient buffers")
	}
	for _, stream := range r.ambience.streams {
		if !rl.IsAudioStreamPlaying(stream) {
			t.Fatal("missing ambient channel")
		}
	}
	for kind := meleeSound(0); kind < meleeSounds; kind++ {
		for variant := 0; variant < 2; variant++ {
			r.melee.play(meleeCue{kind, variant, .3, .5})
		}
	}
	active := func() int {
		n := 0
		for _, pair := range r.melee.sounds {
			for _, sound := range pair {
				if rl.IsSoundPlaying(sound) {
					n++
				}
			}
		}
		return n
	}
	if n := active(); n != meleeVoiceLimit {
		t.Fatal("active voices", n)
	}
	r.ResetSession()
	if rl.IsSoundPlaying(r.sound.sounds[anvilCue]) || rl.IsSoundPlaying(r.sound.sounds[cueID(p.Heal)]) {
		t.Fatal("menu or ability sound survived reset")
	}
	for _, stream := range r.ambience.streams {
		if rl.IsAudioStreamPlaying(stream) {
			t.Fatal("ambience survived disconnect")
		}
	}
	r.ambience.update(s)
	if r.ambience.mix == nil || r.ambience.mix.next <= start-blockSize {
		t.Fatal("ambience did not restart from a fresh mix")
	}
	if r.ambience.buffers != staging {
		t.Fatal("room, menu or reconnect replaced active audio staging memory")
	}
	if active() != 0 {
		t.Fatal("voices survived reconnect")
	}
	m := Menu{Settings: config.DefaultClientSettings()}
	m.Settings.EffectsVolume = 0
	m.Settings.CombatVolume = 0
	m.Settings.AmbienceVolume = 26
	m.Settings.InterfaceVolume = 15
	r.ConfigureAudio(&m, false)
	if rl.GetMasterVolume() != 0 || r.melee.volume != 0 || r.sound.uiGain != .15 || r.ambience.volume != .26 || r.rats[0].volume != 0 {
		t.Fatal("mixer settings not applied")
	}
	m.Settings.EffectsVolume = 53
	r.ConfigureAudio(&m, false)
	if math.Abs(float64(rl.GetMasterVolume()-.53)) > .001 {
		t.Fatal("cannot restore volume")
	}
	r.ambience.close()
	if r.ambience.buffers != nil || r.ambience.streams[0].Buffer != nil || r.ambience.streams[1].Buffer != nil {
		t.Fatal("closing the stereo streams retained staging or device handles")
	}
}
