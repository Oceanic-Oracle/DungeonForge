package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"math"
	"testing"
)

func giveBasic(p *Player, rarities ...string) {
	for _, r := range rarities {
		p.Upgrades[protocol.Upgrade{Ability: protocol.BasicAttack, Rarity: r}] = true
	}
}

func dummyTarget(w *World, id protocol.EntityID, x, y float32) *Enemy {
	e := &Enemy{ID: id, Position: protocol.Vec2{X: x, Y: y}, Radius: .45, HP: 1000, MaxHP: 1000}
	w.Enemies[id] = e
	return e
}

func basicStrike(t *testing.T, w *World, p *Player) {
	t.Helper()
	p.AttackCooldown = 0
	if err := w.attack(p); err != nil {
		t.Fatal(err)
	}
	before := p.BasicProgress
	n := len(w.Projectiles)
	w.updatePlayerAttack(p, p.AttackDuration*.45)
	if before != p.BasicProgress || n != len(w.Projectiles) {
		t.Fatal("early release")
	}
	w.updatePlayerAttack(p, p.AttackDuration)
}

func checkValue(t *testing.T, got, want float32) {
	t.Helper()
	if math.Abs(float64(got-want)) > .001 {
		t.Fatalf("got %g want %g", got, want)
	}
}

func TestBasicEffects(t *testing.T) {
	for _, class := range []protocol.ClassID{protocol.Guardian, protocol.Ranger, protocol.Cleric} {
		for _, r := range []string{"Common", "Rare", "Epic", "Legendary", "all"} {
			t.Run(string(class)+"/"+r, func(t *testing.T) {
				var w *World
				var p *Player
				if r == "all" {
					w, p = collectUpgrades(t, class, protocol.BasicAttack)
				} else {
					w, p = newTestWorld(t, class)
					giveBasic(p, r)
					p.Position = protocol.Vec2{}
					p.Aim = protocol.Vec2{X: 1}
				}
				has := func(k string) bool { return r == "all" || k == r }
				dmg := config.Classes[class].AttackDamage
				if has("Common") {
					dmg *= 1.15
				}
				switch class {
				case protocol.Guardian:
					p.Resources.HP = 50
					basicStrike(t, w, p)
					if p.BasicProgress != (protocol.BasicProgress{}) {
						t.Fatal("miss counted")
					}
					a, b := dummyTarget(w, 40, 1, 0), dummyTarget(w, 41, 2, 1)
					far, out := dummyTarget(w, 42, 6, 0), dummyTarget(w, 43, 6.1, 0)
					if r == "all" {
						p.AvatarUntil = 10
						dmg *= 1.5
						b.Position.X = 3
					}
					for i := 1; i <= 5; i++ {
						da, db := a.HP, b.HP
						basicStrike(t, w, p)
						// The opening miss advanced the swing, but not the upgrade counters.
						want := dmg * [5]float32{20, 28, 18, 20, 28}[i-1] / 22
						if i == 3 && has("Rare") {
							want *= 1.5
						}
						checkValue(t, db-b.HP, want)
						if i == 3 && has("Legendary") {
							want += 15
						}
						checkValue(t, da-a.HP, want)
						if i < 5 {
							checkValue(t, p.Resources.HP, 50)
						}
					}
					hp := float32(50)
					if has("Epic") {
						hp += 5
					}
					checkValue(t, p.Resources.HP, hp)
					wave := float32(0)
					if has("Legendary") {
						wave = 15
					}
					checkValue(t, 1000-far.HP, wave)
					checkValue(t, out.HP, 1000)
				case protocol.Ranger:
					for range 2 {
						basicStrike(t, w, p)
						if len(w.Projectiles) != 1 {
							t.Fatal("early fan")
						}
						clear(w.Projectiles)
					}
					if r == "all" {
						grantDash(p, "Epic")
						if w.dash(p) != nil || !p.EmpoweredArrow {
							t.Fatal("dash")
						}
						p.Position = protocol.Vec2{}
					}
					basicStrike(t, w, p)
					if p.EmpoweredArrow {
						t.Fatal("unused charge")
					}
					speed := float32(19)
					if has("Rare") {
						speed *= 1.25
					}
					var main *Projectile
					sides := map[bool]bool{}
					for _, shot := range w.Projectiles {
						checkValue(t, shot.Velocity.Length(), speed)
						if shot.Velocity.Y == 0 {
							main = shot
							continue
						}
						if shot.Pierce {
							t.Fatal("side pierces")
						}
						checkValue(t, shot.Damage, dmg*.4)
						checkValue(t, float32(math.Abs(math.Atan2(float64(shot.Velocity.Y), float64(shot.Velocity.X))*180/math.Pi)), 12)
						sides[shot.Velocity.Y > 0] = true
						delete(w.Projectiles, shot.ID)
					}
					if main == nil || (has("Legendary") && len(sides) != 2) || (!has("Legendary") && len(sides) > 0) {
						t.Fatal("fan", sides)
					}
					if r == "all" {
						dmg *= 2
					}
					checkValue(t, main.Damage, dmg)
					a, b := dummyTarget(w, 43, 2, main.Position.Y), dummyTarget(w, 41, 3, main.Position.Y)
					c := dummyTarget(w, 40, 4, main.Position.Y)
					w.updateProjectiles(.2)
					checkValue(t, 1000-a.HP, dmg)
					second := float32(0)
					if has("Epic") {
						second = dmg * .5
					}
					checkValue(t, 1000-b.HP, second)
					checkValue(t, c.HP, 1000)
					if len(w.Projectiles) != 0 {
						t.Fatal("not stopped")
					}
				case protocol.Cleric:
					p.Resources.Mana = 10
					p.Resources.HP = 70
					if err := w.AddPlayer(2, "Tank", protocol.Guardian); err != nil {
						t.Fatal(err)
					}
					ally := w.Players[2]
					ally.Position = protocol.Vec2{Y: 8}
					ally.Resources.HP = 10
					basicStrike(t, w, p)
					w.updateProjectiles(.2)
					clear(w.Projectiles)
					if p.BasicProgress.Epic != 0 || p.Resources.Mana != 10 {
						t.Fatal("miss counted")
					}
					origin, _ := weaponMuzzle(p.Position, p.Aim, p.Class)
					first := dummyTarget(w, 50, 2, origin.Y)
					near := dummyTarget(w, 53, 2, origin.Y+1)
					next := dummyTarget(w, 52, 2, origin.Y-2)
					extra := dummyTarget(w, 51, 2, origin.Y+3)
					for i := 1; i <= 4; i++ {
						basicStrike(t, w, p)
						w.updateProjectiles(.2)
						if i < 4 {
							checkValue(t, ally.Resources.HP, 10)
						}
					}
					checkValue(t, 1000-first.HP, dmg*4)
					mana, hp, chain := float32(10), float32(10), float32(0)
					if has("Rare") {
						mana += 12
					}
					if has("Epic") {
						hp += 6
					}
					if has("Legendary") {
						chain = 32
					}
					checkValue(t, p.Resources.Mana, mana)
					checkValue(t, ally.Resources.HP, hp)
					checkValue(t, 1000-near.HP, chain)
					checkValue(t, 1000-next.HP, chain)
					checkValue(t, extra.HP, 1000)
				}
			})
		}
	}
}
