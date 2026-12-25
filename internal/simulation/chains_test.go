package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"math"
	"testing"
)

func TestChainsDeal(t *testing.T) {
	w, h, b := curseWorld(t)
	w.checkCombatEnd()
	h.Resources.MaxHP = 20
	h.Resources.HP = 20
	d := w.dealFor(h)
	if d.Token == 0 || d.Upgrade.Ability != "" {
		t.Fatal(d)
	}
	a := p.Action{Choice: 1, OfferToken: d.Token}
	if w.chooseDeal(h, a) == nil {
		t.Fatal("unavailable epic")
	}
	before := h.Resources
	a.Choice = 3
	if w.chooseDeal(h, a) != nil || h.Resources != before || !h.deal.Chains {
		t.Fatal(h.deal)
	}
	for _, choice := range []int{1, 2, 3} {
		a.Choice = choice
		if w.chooseDeal(h, a) == nil {
			t.Fatal("repeat")
		}
	}
	if w.chooseDeal(b, p.Action{Choice: 2, OfferToken: w.dealFor(b).Token}) != nil || !b.deal.Declined || b.deal.Chains {
		t.Fatal(b.deal)
	}
	w.damagePlayer(h, 999)
	if !h.Dead {
		t.Fatal("death")
	}
	w.discoverFountain(w.Dungeon.Route()[4])
	if h.Dead || !h.deal.Chains || w.dealFor(h).Token != 0 {
		t.Fatal("revive")
	}
}

func TestChainsCombat(t *testing.T) {
	for _, chains := range []bool{false, true} {
		w, h, _ := curseWorld(t)
		h.deal.Chains = chains
		w.participants = map[*Player]bool{h: true}
		factor := float32(1)
		if chains {
			factor = .85
		}
		check := func(got, want float32) {
			t.Helper()
			if math.Abs(float64(got-want)) > .001 {
				t.Fatalf("chains %v got %f want %f", chains, got, want)
			}
		}
		w.damagePlayer(h, 20)
		check(h.Resources.HP, 180-20*factor)
		h.Resources.HP = 180
		h.sealUsed = false
		h.Relics.Slots[0] = p.StoneSeal
		h.Relics.Best[p.StoneSeal] = 3
		h.ShieldUntil, h.AvatarUntil, h.TemporaryHP = 10, 10, 10
		w.damagePlayer(h, 20)
		check(h.TemporaryHP, 10-8*factor)
		if h.sealUsed || h.Resources.HP != 180 {
			t.Fatal("fully absorbed")
		}
		w.damagePlayer(h, 20)
		check(h.Resources.HP, 180-(16*factor-10)*(1-h.bonus(p.StoneSeal)))
		if !h.sealUsed || h.TemporaryHP != 0 {
			t.Fatal("seal")
		}
		start := h.Position
		h.Input.Move = p.Vec2{X: 1}
		for _, combat := range []bool{true, false} {
			w.participants[h] = combat
			for _, slow := range []bool{false, true} {
				h.Position = start
				speed := config.PlayerSpeed
				if combat && chains {
					speed *= .9
				}
				h.SlowUntil = 0
				if slow {
					h.SlowUntil = 2
					speed *= .45
				}
				for range 30 {
					h.InputAge = 0
					w.updatePlayers(config.FixedDelta)
				}
				check(h.Position.Distance(start), speed)
			}
		}
		h.ShieldUntil, h.AvatarUntil = 0, 0
		before := h.Resources.HP
		w.damagePlayer(h, 10)
		check(before-h.Resources.HP, 10)
	}
}

func TestChainsTraining(t *testing.T) {
	w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.EnableTraining("")
	if err = w.AddPlayer(1, "Hero", p.Cleric); err != nil {
		t.Fatal(err)
	}
	reset := func(cmd string, want bool) {
		t.Helper()
		if err := w.resetTraining(w.Players[1], cmd, ""); err != nil || w.Players[1].deal.Chains != want {
			t.Fatal(cmd, err)
		}
	}
	w.trainingRoom(w.Players[1], w.Dungeon.Room("curse"))
	w.Players[1].deal.Chains = true
	reset("repeat", false)
	w.Players[1].deal.Chains = true
	reset("center", true)
	w.addTrainee(w.Players[1], w.Dungeon.Start, false)
	for id := range w.practice.allies {
		if w.Players[id].deal.Chains {
			t.Fatal("ally inherited chains")
		}
	}
	w.trainingRoom(w.Players[1], w.Dungeon.Room("curse"))
	w.Players[1].deal.Chains = false
	reset("repeat", true)
	reset("reset", false)
}

func TestChainsKing(t *testing.T) {
	for _, class := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
		for _, attack := range []string{"sweep", "hew"} {
			var dashDistance float32
			for _, chains := range []bool{false, true} {
				for _, mode := range []string{"early", "late", "dash"} {
					w := kingArena(t, class)
					h, k := w.Players[1], w.king
					h.deal.Chains = chains
					h.InvulnerableUntil = 0
					dir := p.Vec2{X: 1}
					h.Position = k.boss.Position.Add(dir.Mul(2))
					h.Input.Move = dir
					if attack == "sweep" {
						k.Direction = dir
						// The actual moving blade reaches the center near
						// tick ten. A late retreat catches the slowed
						// hero but the ordinary hero clears the edge.
						gap := float32(1.30)
						if mode == "early" {
							gap += config.PlayerSpeed * config.FixedDelta
						}
						h.Position = k.boss.Position.Add(dir.Mul(gap))
						k.set(p.Sweep, w.Tick, config.KingSweepTicks)
					} else {
						h.Input.Move = p.Vec2{Y: 1}
						k.Direction, k.Length = dir, config.KingHewReach
						// Four sideways steps at full speed clear the mark from this
						// offset; chains slow walking, but do not shorten a dash.
						h.Position.Y += 1.14 // x=2, fan boundary y=2*tan(42°)=1.8008
						ticks := uint64(4)
						if mode == "early" {
							ticks = 5
						}
						k.set(p.KingHew, w.Tick, ticks)
					}
					hp := h.Resources.HP
					if mode == "dash" {
						before := h.Position
						if err := w.dash(h); err != nil {
							t.Fatal(err)
						}
						d := before.Distance(h.Position)
						if chains && d != dashDistance {
							t.Fatal("dash range")
						}
						dashDistance = d
					}
					for range 12 {
						h.InputAge = 0
						kingSteps(w, 1)
					}
					if (h.Resources.HP < hp) != (chains && mode == "late") {
						t.Errorf("%s %s %s chains=%v HP %f -> %f", class, attack, mode, chains, hp, h.Resources.HP)
					}
				}
			}
		}
	}
}
