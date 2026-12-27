package render

import (
	"math"
	"slices"
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func TestSoundDash(t *testing.T) {
	bank := readRoomSamples()
	for _, id := range []cueID{dashCue, dashAltCue} {
		pcm := effectPCM(id, bank)
		var total, tail, delta float64
		for i, v := range pcm {
			total += float64(v * v)
			// Only the soft tail should remain after the hero straightens.
			if i >= 210*sampleRate/1000 {
				tail += float64(v * v)
			}
			if i > 0 {
				d := float64(v - pcm[i-1])
				delta += d * d
			}
		}
		// Adjacent sample differences emphasize the hiss of a dry swing.
		if total < 1 || tail > .05*total || delta > .12*total {
			t.Errorf("%s energy %.2f, tail %.2f, difference energy %.2f", id, total, tail, delta)
		}
	}
}

func TestSoundSkills(t *testing.T) {
	bank := readRoomSamples()
	for _, class := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
		for _, id := range config.UpgradeableSkills[class] {
			pcm := effectPCM(cueID(id), bank)
			var power, peak float64
			for _, v := range pcm {
				power += float64(v * v)
				peak = max(peak, math.Abs(float64(v)))
			}
			if len(pcm) == 0 || power < 1 || math.IsNaN(peak) || peak > 1 || pcm[len(pcm)-1] != 0 {
				t.Fatalf("bad skill sound %s: %d samples, energy %g peak %g", id, len(pcm), power, peak)
			}
			hero := p.PlayerState{ID: 1, Class: class, Skills: map[p.AbilitySlot]p.SkillID{p.SlotQ: id}}
			var events actionSounds
			var got []cueID
			play := func(c actionCue) { got = append(got, c.id) }
			step := func(tick uint64) {
				events.observe(p.Snapshot{Tick: tick, Players: []p.PlayerState{hero}}, play)
			}
			step(1)
			step(2)
			hero.Cooldowns = map[p.AbilitySlot]float32{p.SlotQ: 4}
			step(3)
			step(3)
			step(4)
			hero.Skills = map[p.AbilitySlot]p.SkillID{p.SlotR: id}
			hero.Cooldowns = map[p.AbilitySlot]float32{p.SlotR: 3}
			step(5)
			events = actionSounds{}
			step(6)
			if !slices.Equal(got, []cueID{cueID(id)}) {
				t.Fatalf("%s stale, repeated or missing cast: %v", id, got)
			}
		}
	}
}
func TestSoundStart(t *testing.T) {
	var a gameAudio
	s := p.Snapshot{RunID: 9, WaitingHost: 1}
	if a.enter(s) {
		t.Fatal("anvil in lobby")
	}
	s.WaitingHost = 0
	if !a.enter(s) || a.enter(s) {
		t.Fatal("anvil must strike exactly once")
	}
	a.stop()
	if a.enter(s) {
		t.Fatal("anvil replayed on reconnect")
	}
	s.RunID++
	s.Training.Epoch = 1
	if a.enter(s) {
		t.Fatal("anvil on training reset")
	}
	s.Training.Epoch = 0
	if !a.enter(s) {
		t.Fatal("new campaign silent")
	}
}

func TestSoundEnemyMiss(t *testing.T) {
	var a actionSounds
	a.join(p.Snapshot{Tick: 100})
	var got []cueID
	for tick := uint64(101); tick < 120; tick++ {
		a.observe(p.Snapshot{Tick: tick, Enemies: []p.EnemyState{
			{Kind: p.SkeletonWarrior, State: "attack", PhaseTick: 100},
			{Kind: p.Spearman, State: "thrust", PhaseTick: 100},
			{Kind: p.Ghoul, State: "claw", ImpactTick: 108, Dead: true},
		}}, func(c actionCue) { got = append(got, c.id) })
	}
	if !slices.Equal(got, []cueID{"swing", "swing"}) {
		t.Fatal(got)
	}
}
func TestSoundAttackAndContacts(t *testing.T) {
	for _, class := range []p.ClassID{p.Ranger, p.Cleric} {
		var a actionSounds
		hero := p.PlayerState{ID: 1, Class: class, AttackDuration: 1, AttackStateLeft: .6, AttackPending: true}
		a.join(p.Snapshot{Tick: 12, Players: []p.PlayerState{hero}})
		hero.AttackStateLeft = .5
		hero.DashCooldown = 1
		s := p.Snapshot{Tick: 15, Players: []p.PlayerState{hero},
			Projectiles: []p.ProjectileState{{ID: 22, Hostile: true, Kind: p.FireBolt}},
			Hits: []p.HitEffect{
				{ID: 1, TargetID: 1, Tick: 13, Heavy: true, Damage: 32},
				{ID: 2, TargetID: 1, Tick: 14, Absorbed: 15},
				{ID: 3, TargetID: 2, Tick: 15, Damage: 18},
				{ID: 4, TargetID: 2, Tick: 15, Sword: &p.SwordContact{}},
				{ID: 5, TargetID: 2, Tick: 10},
			}}
		var got []cueID
		play := func(c actionCue) { got = append(got, c.id) }
		a.observe(s, play)
		a.observe(s, play)
		s.Tick = 18
		s.Players[0].AttackStateLeft = .4
		a.observe(s, play)
		shot := bowCue
		if class == p.Cleric {
			shot = boltCue
		}
		if !slices.Equal(got, []cueID{dashCue, shot, hostileCue, crushCue, armorCue, "bone"}) {
			t.Fatal(got)
		}
	}
}
