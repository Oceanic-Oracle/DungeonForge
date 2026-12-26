package simulation

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"math"
	"testing"
)

// Compare the base skill against each single upgrade via the same bind,
// toggle and Q action that the polygon client sends to the host.
func TestGuardian46aEverySkillAndUpgrade(t *testing.T) {
	for _, id := range []p.SkillID{p.ShieldBash, p.IronStep, p.Riposte, p.ChainGrasp, p.Earthsplitter, p.LastBastion} {
		for _, rarity := range []string{"", "Common", "Rare", "Epic", "Legendary"} {
			t.Run(string(id)+"/"+rarity, func(t *testing.T) {
				w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
				if err != nil {
					t.Fatal(err)
				}
				w.EnableTraining("off")
				if err := w.AddPlayer(1, "guard", p.Guardian); err != nil {
					t.Fatal(err)
				}
				h := w.Players[1]
				h.Position = p.Vec2{}
				h.RoomID = "hub"
				h.Aim = p.Vec2{Y: 1}
				w.Tick = 30
				w.Time = 1
				seq := uint32(0)
				send := func(a p.Action) error {
					seq++
					a.Sequence = seq
					a.Epoch = w.practice.Epoch
					return w.ApplyAction(h.ID, a)
				}
				if err := send(p.Action{Kind: p.ActionTraining, Command: "bind", Slot: p.SlotQ, Upgrade: p.Upgrade{Ability: id}}); err != nil {
					t.Fatal(err)
				}
				if rarity != "" {
					if err := send(p.Action{Kind: p.ActionTraining, Command: "toggle", Upgrade: p.Upgrade{Ability: id, Rarity: rarity}}); err != nil {
						t.Fatal(err)
					}
				}
				foes := []*Enemy{}
				add := func(y float32, k p.EnemyKind) *Enemy {
					e := &Enemy{ID: p.EntityID(180 + len(foes)), RoomID: "hub", Kind: k, Position: p.Vec2{Y: y}, Radius: .32, HP: 900, MaxHP: 900, State: "move", AttackPending: true}
					foes = append(foes, e)
					w.Enemies[e.ID] = e
					return e
				}
				dist := float32(1.75)
				if id == p.ChainGrasp {
					dist = 6
				}
				if id == p.Earthsplitter {
					dist = 1.15
				}
				e := add(dist, p.SkeletonWarrior)
				e2, e3 := add(dist+.17, p.SkeletonWarrior), add(dist+.29, p.SkeletonWarrior)
				if id == p.Earthsplitter {
					e2.Position.Y = 6.7
					e3.Position.Y = 4.85
				}
				if id == p.IronStep {
					e2.Position.Y = 3.55
					e3.Position.X = 4
				}
				caster := p.Action{Kind: p.ActionAbility, Slot: p.SlotQ, HasAim: true, AimPoint: p.Vec2{Y: 7}}
				// Refused casts cannot pay mana or begin the shared skill timer.
				h.Resources.Mana = 0
				if err := send(caster); err == nil || len(w.Areas) > 0 || h.Cooldowns[id] != 0 {
					t.Fatal("unfunded cast", err)
				}
				h.Resources.Mana = 100
				if err := send(caster); err != nil {
					t.Fatal(err)
				}
				a := config.SkillStats(id, config.Classes[p.Guardian].Abilities[id], h.Upgrades)
				if len(w.Areas) != 1 || h.Cooldowns[id] != a.Cooldown || h.Resources.Mana != 100-a.Mana {
					t.Fatal("cost/cooldown", h.Cooldowns, h.Resources)
				}
				before := h.Resources
				if err := send(caster); err == nil || h.Resources != before || len(w.Areas) != 1 {
					t.Fatal("duplicated cast")
				}
				if rarity != "" && a == config.SkillStats(id, config.Classes[p.Guardian].Abilities[id], nil) {
					t.Fatal("no stat change")
				}
				advance := func(n int) {
					for i := 0; i < n; i++ {
						w.Tick++
						w.Time += config.FixedDelta
						w.updateSkills(config.FixedDelta)
					}
				}
				switch id {
				case p.ShieldBash:
					if e.HP != 848 || e.AttackPending || e.State != "stunned" || e.StateLeft != a.Stun || (e.Position.Y > dist+.5) != (rarity == "Epic") || (e2.HP < 900) != (rarity == "Legendary") || (e3.HP < 900) != (rarity == "Legendary") {
						t.Fatal("bash", e, e2.HP, e3.HP)
					}
				case p.IronStep:
					if math.Abs(float64(h.Position.Y-a.Radius)) > .005 || h.InvulnerableUntil > w.Time || e.HP != 874 || (h.HasteUntil > w.Time) != (rarity == "Epic") {
						t.Fatal("step", h.Position, h.HasteUntil, e.HP)
					}
					hp := e2.HP
					advance(6)
					if (e2.HP < hp) != (rarity == "Legendary") {
						t.Fatal("finisher", e2.HP, hp)
					}
					e.Position.X = 4
					e3.Position.X = 0
					advance(2)
					if e3.HP != 900 {
						t.Fatal("premature echo")
					}
					advance(10)
					if e3.HP != 886 || (rarity != "Legendary" && e.HP != 874) {
						t.Fatal("echo must check the lane once at 0.3s", e.HP, e3.HP)
					}
				case p.Riposte:
					// Wrong side does not consume, even though it damages the hero.
					base := h.Resources.HP
					w.enemyHitAlong(e.ID, h, 10, p.Vec2{Y: 1})
					if h.Resources.HP != base-10 || e.HP != 900 {
						t.Fatal("wrong face")
					}
					if rarity == "Rare" {
						advance(29)
					} // base stance would have expired
					wantHP, wantEnemy := base-10, float32(834)
					if rarity == "Rare" {
						wantHP, wantEnemy = base-13, 856
					}
					mana := h.Resources.Mana
					w.enemyHitAlong(e.ID, h, 10, p.Vec2{Y: -1})
					if h.Resources.HP != wantHP || e.HP != wantEnemy || h.Resources.Mana != mana+a.Refund || (e2.HP < 900) != (rarity == "Legendary") {
						t.Fatal("failed parry", h.Resources, e.HP, e2.HP)
					}
					w.enemyHitAlong(e.ID, h, 10, p.Vec2{Y: -1})
					if h.Resources.HP != wantHP-10 || e.HP != wantEnemy {
						t.Fatal("parried twice")
					}
				case p.ChainGrasp:
					advance(3)
					if e.HP != 900 || e.Position.Y != dist {
						t.Fatal("damage or pull before visible contact", e)
					}
					advance(1)
					if e.HP != 872 || e.Position.Y != dist {
						t.Fatal("hook contact out of sync", e)
					}
					advance(3)
					if e.Position.Y >= dist || e.Position.Y <= dist-4 {
						t.Fatal("missing reel travel", e)
					}
					advance(5)
					if e.HP != 852 || e.Position.Y >= dist-4 || (e.RootUntil > w.Time) != (rarity == "Epic") || (e2.HP < 900) != (rarity == "Legendary") || e3.HP != 900 {
						t.Fatal("pull", e, e2.HP)
					}
				case p.Earthsplitter:
					if e.HP != 900 {
						t.Fatal("premature crest")
					}
					advance(4)
					if e.HP != 900-a.Damage || (e.SlowUntil > w.Time) != (rarity == "Epic") {
						t.Fatal("first crest", e.HP, e.SlowUntil)
					}
					advance(28)
					if (e2.HP < 900) != (rarity == "Rare") || e3.HP == 900 {
						t.Fatal("sequence", e2.HP, e3.HP)
					}
					if rarity == "Legendary" && e.HP != 900-a.Damage-a.LastDamage {
						t.Fatal("no return", e.HP)
					}
				case p.LastBastion:
					ally := w.addTrainee(h, p.Vec2{X: 1}, false)
					if rarity == "Rare" {
						ally.Position.X = 4.5
					}
					ally.Resources.HP = 65
					w.enemyHitAlong(e.ID, ally, 0, p.Vec2{})
					if w.Areas[0].VolleyCount != a.Count {
						t.Fatal("spent on zero")
					}
					for i := 0; i < a.Count; i++ {
						w.enemyHitAlong(e.ID, ally, 20, p.Vec2{X: 1})
						if i < a.Count-1 && e.HP != 900-10*float32(i+1) {
							t.Fatal("missing guard pulse", e.HP)
						}
						if w.Areas[0].VolleyCount != a.Count-i-1 {
							t.Fatal("charges")
						}
					}
					want := float32(65) + a.Healing
					if ally.Resources.HP != want || e.HP != 852-float32(a.Count)*10 || !w.Areas[0].StrongFinal {
						t.Fatal("shatter", ally.Resources.HP, want, e.HP)
					}
					w.enemyHitAlong(e.ID, ally, 20, p.Vec2{X: 1})
					if ally.Resources.HP != want-20 || e.HP != 852-float32(a.Count)*10 {
						t.Fatal("repeated shatter")
					}
				}
			})
		}
	}
}
func TestGuardian46aCrestOverlap(t *testing.T) {
	w, h := newTestWorld(t, p.Guardian)
	h.Position = p.Vec2{}
	w.Dungeon.Props = nil
	h.Skills[p.SlotQ] = p.Earthsplitter
	overlap := dummyTarget(w, 80, 2.15, 0)
	tip := dummyTarget(w, 81, 5.2, 0)
	if err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionAbility, Sequence: 1, Slot: p.SlotQ, HasAim: true, AimPoint: tip.Position}); err != nil {
		t.Fatal(err)
	}
	advanceClericEffects(w, 18)
	if overlap.HP != 1000-38-19 || tip.HP != 1000-38-22 {
		t.Fatal("overlap or end bonus", overlap.HP, tip.HP)
	}
}

func TestGuardian46aPullLegalityAndRushLocks(t *testing.T) {
	w, err := NewWorldWithLayout(15, dungeon.TrainingLayout(15))
	if err != nil {
		t.Fatal(err)
	}
	w.AddPlayer(91, "test", p.Guardian)
	h := w.Players[91]
	h.Position = p.Vec2{}
	h.RoomID = "hub"
	h.Aim = p.Vec2{Y: 1}
	h.Skills[p.SlotQ] = p.ChainGrasp
	hp := h.Resources
	if w.useAbility(h, p.SlotQ) == nil || hp != h.Resources || h.Cooldowns[p.ChainGrasp] != 0 {
		t.Fatal("miss spent mana")
	}
	boss := &Enemy{ID: 99, Kind: p.Morgrave, Position: p.Vec2{Y: 4}, RoomID: "hub", HP: 200, MaxHP: 200, Radius: .55, AttackPending: true}
	w.Enemies[boss.ID] = boss
	h.Upgrades[p.Upgrade{Ability: p.ChainGrasp, Rarity: "Epic"}] = true
	if err := w.useAbility(h, p.SlotQ); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 11; i++ {
		w.Tick++
		w.Time += config.FixedDelta
		w.updateSkills(config.FixedDelta)
	}
	if boss.Position.Y != 4 || boss.HP != 152 || !boss.AttackPending || boss.RootUntil != 0 {
		t.Fatal("controlled boss", boss)
	}
	h.Skills[p.SlotR] = p.IronStep
	h.RootedUntil = 99
	hp = h.Resources
	if w.useAbility(h, p.SlotR) == nil || h.Resources != hp || h.Cooldowns[p.IronStep] != 0 {
		t.Fatal("rooted dash")
	}
}

func TestGuardian46aIronStepCannotPassCryptGate(t *testing.T) {
	f := newCryptKeyFixture(t, true)
	w := f.w
	f.approach.Visited = true
	f.approach.State = dungeon.RoomCleared
	w.Dungeon.SetCampaignBossLocks()
	h := w.Players[1]
	h.Position = f.gate.Position.Sub(f.gate.Inward.Mul(2))
	h.RoomID = w.Dungeon.FindRoom(h.Position)
	h.Skills[p.SlotQ] = p.IronStep
	h.Upgrades[p.Upgrade{Ability: p.IronStep, Rarity: "Rare"}] = true // 4.5 m, longer than the ordinary dash
	h.Aim = f.gate.Inward
	err := w.ApplyAction(h.ID, p.Action{Kind: p.ActionAbility, Sequence: 1, Slot: p.SlotQ, HasAim: true, AimPoint: f.gate.Position.Add(f.gate.Inward.Mul(2))})
	if err != nil {
		t.Fatal(err)
	}
	if h.Position.Sub(f.gate.Position).Dot(f.gate.Inward) >= 0 || !f.gate.KeySealed() || w.lich != nil {
		t.Fatal("crossed locked crypt", h.Position)
	}
}
