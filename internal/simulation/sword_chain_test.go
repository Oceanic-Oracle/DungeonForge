package simulation

import (
	"math"
	"testing"

	"dungeonforge/internal/protocol"
)

func TestSwordChain(t *testing.T) {
	w, h := newTestWorld(t, protocol.Guardian)
	h.Position = protocol.Vec2{}
	h.Aim = protocol.Vec2{X: 1}
	front := dummyTarget(w, 40, 1, 0)
	flank := dummyTarget(w, 41, .25, 1)
	for i, dmg := range []float32{18, 20, 28, 18} {
		hp := front.HP
		if err := w.attack(h); err != nil {
			t.Fatal(err)
		}
		if w.attack(h) == nil {
			t.Fatal("cooldown bypassed")
		}
		checkValue(t, h.AttackDuration*30, []float32{15, 17, 21, 15}[i])
		w.updatePlayerAttack(h, h.AttackDuration*.59)
		checkValue(t, front.HP, hp)
		w.updatePlayerAttack(h, h.AttackDuration*.02)
		checkValue(t, hp-front.HP, dmg)
		hit := w.HitEffects[len(w.HitEffects)-1].Sword
		if hit == nil || hit.Owner != h.ID || hit.Step != uint8(i%3+1) {
			t.Fatal("contact", hit)
		}
		w.updatePlayerAttack(h, h.AttackDuration)
		checkValue(t, hp-front.HP, dmg)
		w.Tick += uint64(h.AttackDuration*30 + .5)
		h.AttackCooldown = 0
	}
	checkValue(t, flank.HP, 972)
	w.Tick += 37
	basicStrike(t, w, h)
	if h.swordStep != 1 {
		t.Fatal("chain did not expire")
	}
}

func TestSwordMissTurnAndDeath(t *testing.T) {
	w, h := newTestWorld(t, protocol.Guardian)
	giveBasic(h, "Rare", "Epic", "Legendary")
	h.Position = protocol.Vec2{}
	h.Aim = protocol.Vec2{X: 1}
	e := dummyTarget(w, 40, -1, 0)
	basicStrike(t, w, h)
	if h.swordStep != 1 || h.BasicProgress != (protocol.BasicProgress{}) || e.HP != 1000 {
		t.Fatal("miss advanced hit counter or failed to advance chain")
	}
	h.Aim.X = -1
	basicStrike(t, w, h)
	if h.swordStep != 2 || h.BasicProgress != (protocol.BasicProgress{Rare: 1, Epic: 1, Legendary: 1}) || e.HP != 980 {
		t.Fatal("return cut missed new direction")
	}
	h.AttackCooldown = 0
	h.AvatarUntil = 10
	h.Aim = protocol.Vec2{Y: 1}
	e.Position = protocol.Vec2{Y: 3}
	if err := w.attack(h); err != nil {
		t.Fatal(err)
	}
	h.Aim = protocol.Vec2{X: 1}
	if playerState(h).Aim != h.AttackAim {
		t.Fatal("snapshot lost attack direction")
	}
	checkValue(t, h.AttackRange, 2.3*1.4)
	w.updatePlayerAttack(h, h.AttackDuration*.6)
	checkValue(t, e.HP, 980-28*1.5)
	if h.BasicProgress != (protocol.BasicProgress{Rare: 2, Epic: 2, Legendary: 2}) {
		t.Fatal(h.BasicProgress)
	}
	h.Dead = true
	w.Step(1. / 30)
	if h.swordStep != 0 || h.AttackPending {
		t.Fatal("chain survived death")
	}
}

func TestSwordSectorBoundaries(t *testing.T) {
	for i, halfAngle := range []float64{60, 70, 85} {
		w, h := newTestWorld(t, protocol.Guardian)
		h.Position = protocol.Vec2{}
		h.Aim = protocol.Vec2{Y: 1}
		h.swordStep = uint8(i)
		h.swordDeadline = w.Tick
		target := func(id protocol.EntityID, degrees float64) *Enemy {
			angle := degrees * math.Pi / 180
			return dummyTarget(w, id, 2.3*float32(math.Sin(angle)), 2.3*float32(math.Cos(angle)))
		}
		inside := target(40, halfAngle-.1)
		outside := target(41, halfAngle+.1)
		basicStrike(t, w, h)
		checkValue(t, h.AttackRange, 2.3)
		checkValue(t, 1000-inside.HP, []float32{18, 20, 28}[i])
		checkValue(t, outside.HP, 1000)
	}
}

func TestSwordResetFromEnd(t *testing.T) {
	for _, idle := range []uint64{36, 37} {
		w, h := newTestWorld(t, protocol.Guardian)
		basicStrike(t, w, h)
		w.Tick += 15 + idle
		basicStrike(t, w, h)
		want := uint8(2)
		if idle > 36 {
			want = 1
		}
		if h.swordStep != want {
			t.Fatalf("%d idle ticks: step %d, want %d", idle, h.swordStep, want)
		}
	}
}
