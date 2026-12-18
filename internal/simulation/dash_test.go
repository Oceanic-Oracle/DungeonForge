package simulation

import (
	"fmt"
	"testing"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
)

func grantDash(p *Player, rarities ...string) {
	for _, r := range rarities {
		p.Upgrades[protocol.Upgrade{Ability: protocol.Dash, Rarity: r}] = true
	}
}

func TestDashRolls(t *testing.T) {
	w, p := newTestWorld(t, protocol.Ranger)
	counts := map[string]int{}
	noSkill := 0
	for i := 0; i < 2000; i++ {
		f := fmt.Sprint(i)
		offer := w.rollOffer(p, f)
		if offer != w.rollOffer(p, f) {
			t.Fatal("rerolled")
		}
		seen := map[protocol.Reward]bool{}
		skills, upgrades := 0, 0
		for _, r := range offer.Choices {
			if seen[r] {
				t.Fatal("duplicate", r)
			}
			seen[r] = true
			if r.Skill != "" {
				skills++
			}
			if r.Upgrade.Ability == protocol.Dash {
				counts[r.Upgrade.Rarity]++
				upgrades++
			}
		}
		if skills == 0 {
			noSkill++
		}
		if upgrades > 1 {
			t.Fatal("multiple dash rewards")
		}
	}
	t.Logf("2000 rolls: %v, without a skill: %d", counts, noSkill)
	if noSkill == 0 || counts["Common"] <= counts["Legendary"] || counts["Legendary"] == 0 {
		t.Fatal(counts, noSkill)
	}
}

// Find fountain IDs by real rolls.
func collectDash(t *testing.T, class protocol.ClassID) (*World, *Player) {
	t.Helper()
	return collectUpgrades(t, class, protocol.Dash)
}
func collectUpgrades(t *testing.T, class protocol.ClassID, ability protocol.SkillID) (*World, *Player) {
	t.Helper()
	w, p := newTestWorld(t, class)
	_, active := config.Classes[class].Abilities[ability]
	if active {
		p.Skills["Q"] = ability
	}
	w.Dungeon.Fountains = nil
	for i, r := range []string{"Legendary", "Rare", "Common", "Epic"} {
		pos := protocol.Vec2{X: float32(i*6 - 9), Y: 67}
		var id string
		choice := 0
		for j := 0; j < 1000 && choice == 0; j++ {
			id = fmt.Sprintf("test-%d-%d", i, j)
			for k, o := range w.rollOffer(p, id).Choices {
				if p.Upgrades[o.Upgrade] {
					t.Fatal("owned upgrade rolled")
				}
				if o.Upgrade.Ability == ability && o.Upgrade.Rarity == r {
					choice = k + 1
				}
			}
		}
		w.Dungeon.Fountains = append(w.Dungeon.Fountains, dungeon.Fountain{ID: id, Position: pos})
		p.Position = pos
		if err := w.ActivateFountain(p.ID); err != nil {
			t.Fatal(err)
		}
		offer := p.Offer
		if w.ActivateFountain(p.ID) != nil || p.Offer != offer {
			t.Fatal("offer changed")
		}
		a := protocol.Action{Kind: protocol.ActionUpgrade, Choice: choice, OfferToken: offer.Token, Slot: "Q", Sequence: 1}
		if w.ChooseUpgrade(p.ID, a) == nil {
			t.Fatal("accepted slot")
		}
		a.Slot = ""
		if err := w.ApplyAction(p.ID, a); err != nil {
			t.Fatal(err)
		}
		if w.ChooseUpgrade(p.ID, a) == nil || !p.Upgrades[protocol.Upgrade{Ability: ability, Rarity: r}] || p.Level != 2+i {
			t.Fatal(r, p.Level)
		}
		w.RemovePlayer(p.ID)
		if err := w.AddPlayer(p.ID+1, p.Name, class); err != nil {
			t.Fatal(err)
		}
		p = w.Players[p.ID]
	}
	if len(w.Snapshot().Players[0].Upgrades) != 4 || active && (len(p.Skills) != 1 || p.Skills["Q"] != ability) || !active && len(p.Skills) != 0 {
		t.Fatal("lost upgrades")
	}
	fresh, q := newTestWorld(t, class)
	if len(q.Upgrades) > 0 || len(fresh.Snapshot().Players[0].Upgrades) > 0 {
		t.Fatal("new run")
	}
	p.Position = protocol.Vec2{}
	p.Aim = protocol.Vec2{X: 1}
	return w, p
}

func TestDashSingleUpgrades(t *testing.T) {
	for class := range config.Classes {
		for _, r := range config.UpgradeRarities {
			t.Run(string(class)+"/"+r, func(t *testing.T) {
				w, p := newTestWorld(t, class)
				grantDash(p, r)
				p.Position = protocol.Vec2{}
				p.Aim = protocol.Vec2{X: 1}
				ally := &Player{ID: 2, Position: protocol.Vec2{X: 1}}
				w.Players[2] = ally
				e := &Enemy{ID: 40, Position: protocol.Vec2{X: 2}, HP: 100}
				w.Enemies[e.ID] = e
				mana := p.Resources.Mana
				cleanse := r == "Legendary" && class != protocol.Ranger
				if cleanse {
					p.RootedUntil, p.SlowUntil = 1, 1
				}
				if err := w.dash(p); err != nil {
					t.Fatal(err)
				}
				cost, cd := float32(20), float32(1.2)
				if r == "Common" {
					if class == protocol.Ranger {
						cd = .96
					} else {
						cost = 15
					}
				}
				if mana-p.Resources.Mana != cost || p.DashCooldown < cd-.0001 || p.DashCooldown > cd+.0001 || p.RootedUntil+p.SlowUntil != 0 {
					t.Fatal("resources or cleanse", p)
				}
				if (p.ShieldUntil == 1) != (class == protocol.Guardian && r == "Rare") || (e.State == "stunned") != (class == protocol.Guardian && r == "Epic") {
					t.Fatal("guardian effects")
				}
				if (len(w.Traps) == 1) != (class == protocol.Ranger && r == "Rare") || p.EmpoweredArrow != (class == protocol.Ranger && r == "Epic") || (len(w.Ghosts) == 1) != (class == protocol.Ranger && r == "Legendary") {
					t.Fatal("ranger effects")
				}
				w.Time = 1
				w.updateSkills(config.FixedDelta)
				if (e.HP == 94) != (class == protocol.Cleric && r == "Rare") || (ally.ShieldUntil == 2) != (class == protocol.Cleric && r == "Epic") || w.DashEffects[0].Teleport != (class == protocol.Cleric && r == "Legendary") {
					t.Fatal("cleric effects")
				}
			})
		}
	}
}

func TestDecoyRangeAndReconnect(t *testing.T) {
	w, p := newTestWorld(t, protocol.Ranger)
	p.Position = protocol.Vec2{Y: 29}
	p.Aim = protocol.Vec2{X: 1}
	grantDash(p, "Epic", "Rare", "Legendary")
	if err := w.dash(p); err != nil {
		t.Fatal(err)
	}
	e := &Enemy{Position: protocol.Vec2{Y: 31}}
	if w.selectTarget(e) != p {
		t.Fatal("lure through door")
	}
	e.Position.Y = 29 - config.DecoyRange - .01
	if w.selectTarget(e) != p {
		t.Fatal("out of range")
	}
	e.Position.Y = 29 - config.DecoyRange
	lure := w.selectTarget(e)
	if !lure.Decoy {
		t.Fatal("boundary")
	}
	e.TargetCooldown = 1
	e.Position.Y -= .01
	if w.selectTarget(e) != p {
		t.Fatal("cached decoy outside range")
	}
	w.RemovePlayer(p.ID)
	w.updateGhosts(.1)
	if err := w.AddPlayer(2, p.Name, p.Class); err != nil {
		t.Fatal(err)
	}
	if lure.Owner != 2 || w.Ghosts[lure.ID] != lure || !w.Players[2].EmpoweredArrow {
		t.Fatal("reconnect")
	}
	for _, trap := range w.Traps {
		if trap.OwnerID != 2 {
			t.Fatal("lost trap")
		}
	}
	w.damagePlayer(lure, 30)
	if w.selectTarget(e) != w.Players[2] || len(w.Ghosts) > 0 {
		t.Fatal("dead lure")
	}
}

func TestDashRefusals(t *testing.T) {
	for class := range config.Classes {
		w, p := newTestWorld(t, class)
		grantDash(p, "Rare", "Epic", "Common")
		p.RootedUntil, p.SlowUntil = 3, 3
		check := func() {
			t.Helper()
			root, slow := p.RootedUntil, p.SlowUntil
			pos, resources, cd := p.Position, p.Resources, p.DashCooldown
			if w.dash(p) == nil || p.Position != pos || p.Resources != resources || p.DashCooldown != cd || p.InvulnerableUntil != 0 || p.ShieldUntil != 0 || p.EmpoweredArrow || len(w.Areas)+len(w.Ghosts)+len(w.Traps)+len(w.DashEffects) != 0 || p.RootedUntil != root || p.SlowUntil != slow {
				t.Fatal(class, "refusal changed state")
			}
		}
		check()
		grantDash(p, "Legendary")
		if class == protocol.Ranger {
			check()
			p.RootedUntil, p.SlowUntil = 0, 0
		}
		p.StunnedUntil = 1
		check()
		p.StunnedUntil = 0
		p.DashCooldown = 1
		check()
		p.DashCooldown = 0
		cost, _ := config.DashStats(class, p.Upgrades)
		p.Resources.Mana = cost - 1
		check()
		p.Resources.Mana = cost
		p.Position = protocol.Vec2{Y: 29.2}
		p.Aim = protocol.Vec2{Y: 1}
		check()
	}
}

func TestGuardianDashSet(t *testing.T) {
	w, p := collectDash(t, protocol.Guardian)
	p.RootedUntil, p.SlowUntil = 3, 3
	p.Resources.Mana = 15
	e := &Enemy{ID: 40, Position: protocol.Vec2{X: 2, Y: config.DashPathRadius}, State: "attack", AttackPending: true, StateLeft: 2}
	far := &Enemy{ID: 41, Position: protocol.Vec2{X: 2, Y: config.DashPathRadius + .01}}
	w.Enemies[e.ID], w.Enemies[far.ID] = e, far
	if err := w.dash(p); err != nil {
		t.Fatal(err)
	}
	if e.AttackPending || e.State != "stunned" || e.StateLeft != 1 || far.State == "stunned" || p.RootedUntil+p.SlowUntil != 0 || p.ShieldUntil != 1 || p.Resources.Mana != 0 || p.DashCooldown != config.DashCooldown {
		t.Fatal(e, p)
	}
	w.Time = .5
	hp := p.Resources.HP
	w.damagePlayer(p, 10)
	if p.Resources.HP != hp-4 {
		t.Fatal("shield strength")
	}
	w.Time = 1
	w.damagePlayer(p, 10)
	if p.Resources.HP != hp-14 {
		t.Fatal("shield expiry")
	}
	p.ShieldUntil = 6
	p.Aim.X = -1
	p.DashCooldown = 0
	p.Resources.Mana = 15
	if w.dash(p) != nil || p.ShieldUntil != 6 {
		t.Fatal("shield shortened")
	}
}

func TestRangerDashSet(t *testing.T) {
	w, p := collectDash(t, protocol.Ranger)
	w.summon(p, p.Aim)
	w.applySkill(p, protocol.Snare, p.Aim, p.Position)
	old := w.nextID
	mana := p.Resources.Mana
	if err := w.dash(p); err != nil {
		t.Fatal(err)
	}
	if p.DashCooldown < .9599 || p.DashCooldown > .9601 || p.Resources.Mana != mana-20 || len(w.Traps) != 2 || len(w.Ghosts) != 3 || !p.EmpoweredArrow {
		t.Fatal(p)
	}
	var lure *Player
	for _, g := range w.Ghosts {
		if g.Decoy {
			lure = g
		}
	}
	if lure == nil || lure.Position != (protocol.Vec2{}) || lure.Resources.HP != 30 {
		t.Fatal(lure)
	}
	e := &Enemy{ID: 40, Kind: protocol.SkeletonWarrior, Position: protocol.Vec2{Y: 1}, TargetID: p.ID, TargetCooldown: 2, Threat: map[protocol.EntityID]float32{p.ID: 1000}, Damage: 20}
	w.Enemies[e.ID] = e
	if w.selectTarget(e) != lure {
		t.Fatal("did not override cached high threat target")
	}
	w.updateWarrior(e, lure, config.FixedDelta)
	for i := 0; i < 18; i++ {
		w.updateWarrior(e, lure, config.FixedDelta)
	}
	if lure.Resources.HP != 10 {
		t.Fatal("warrior did not hit decoy", lure.Resources.HP)
	}
	lure.StunnedUntil = 0
	w.updateGhosts(.1)
	if lure.Position.Y == 0 || lure.Position.X != 0 || len(w.Projectiles) != 2 {
		t.Fatal("decoy motion or ghost shots", lure.Position, len(w.Projectiles))
	}
	base := config.Classes[p.Class].AttackDamage
	for _, shot := range w.Projectiles {
		if shot.OwnerID == lure.ID || shot.Damage != base*.5 {
			t.Fatal(shot)
		}
	}
	p.Aim.X = -1
	p.DashCooldown = 0
	if w.dash(p) != nil || len(w.Traps) != 2 || w.Traps[old] != nil || len(w.Ghosts) != 3 || w.Ghosts[lure.ID] != nil {
		t.Fatal("replacement")
	}
	found := false
	for _, trap := range w.Traps {
		if trap.Position.Distance(protocol.Vec2{X: 4}) < .001 {
			found = true
		}
	}
	if !found {
		t.Fatal("missing start trap")
	}
	w.applySkill(p, protocol.PowerShot, p.Aim, p.Position)
	if !p.EmpoweredArrow || w.Projectiles[w.nextID].Damage != 50 {
		t.Fatal("skill consumed charge")
	}
	for _, factor := range []float32{2, 1} {
		p.AttackCooldown = 0
		if w.attack(p) != nil {
			t.Fatal("attack")
		}
		w.updatePlayerAttack(p, 1)
		if p.EmpoweredArrow || w.Projectiles[w.nextID].Damage != base*factor {
			t.Fatal("wrong arrow", w.Projectiles[w.nextID])
		}
	}
	w.Time = 3
	w.updateGhosts(.1)
	if len(w.Ghosts) != 2 {
		t.Fatal("expiry")
	}
}

func TestClericDashSet(t *testing.T) {
	w, p := collectDash(t, protocol.Cleric)
	p.RootedUntil, p.SlowUntil = 3, 3
	p.Resources.Mana = 15
	for i, class := range []protocol.ClassID{protocol.Ranger, protocol.Guardian} {
		id := protocol.EntityID(21 + i)
		if err := w.AddPlayer(id, fmt.Sprint("ally", i), class); err != nil {
			t.Fatal(err)
		}
		w.Players[id].Position = protocol.Vec2{X: float32(i + 1)}
	}
	w.Players[22].Dead = true

	e := &Enemy{ID: 40, Position: protocol.Vec2{X: 2}, HP: 100}
	w.Enemies[40] = e
	if err := w.dash(p); err != nil {
		t.Fatal(err)
	}
	s := w.Snapshot()
	if !s.Dashes[0].Teleport || p.Position.Distance(protocol.Vec2{X: 4}) > .001 || p.RootedUntil+p.SlowUntil != 0 || p.Resources.Mana != 0 || p.ShieldUntil != 0 || w.Players[21].ShieldUntil != 2 || w.Players[22].ShieldUntil != 0 || len(s.Areas) != 1 || len(s.Areas[0].Path) < 2 {
		t.Fatal(p, s.Areas)
	}
	for tick := 1; tick <= 120; tick++ {
		w.Time = float32(tick) * config.FixedDelta
		w.updateSkills(config.FixedDelta)
		if e.HP != 100-float32(min(tick/30, 3)*6) {
			t.Fatal(tick, e.HP)
		}
	}
	if len(w.Areas) != 0 {
		t.Fatal("expired trail")
	}
}

func TestDashPathConstraints(t *testing.T) {
	w, p := newTestWorld(t, protocol.Cleric)
	grantDash(p, "Legendary", "Rare", "Epic")
	p.Position = protocol.Vec2{Y: 28}
	if w.dash(p) != nil || p.Position.Y >= 30-config.PlayerRadius {
		t.Fatal("closed door", p.Position)
	}
	if w.onDashPath([]protocol.Vec2{{X: -1, Y: 29.65}, {X: 1, Y: 29.65}}, protocol.Vec2{Y: 30.35}) {
		t.Fatal("through closed door")
	}
	p.DashCooldown = 0
	p.Position = protocol.Vec2{X: 8, Y: 66}
	p.Aim = protocol.Vec2{X: 1, Y: 1}
	if w.dash(p) != nil || p.Position.X > 9.46 {
		t.Fatal("wall", p.Position)
	}
	path := w.Areas[1].Path
	if len(path) < 3 {
		t.Fatal("missing slide", path)
	}
	e := &Enemy{ID: 40, Position: path[1], HP: 100}
	w.Enemies[40] = e
	w.Time = 1
	w.updateSkills(config.FixedDelta)
	if e.HP != 94 {
		t.Fatal("multiple hits at bend", e.HP)
	}
	w, g, _ := rewardParty(t)
	if err := w.AddPlayer(3, "healer", protocol.Cleric); err != nil {
		t.Fatal(err)
	}
	p = w.Players[3]
	grantDash(p, "Legendary", "Rare")
	p.Position = protocol.Vec2{Y: 56}
	if w.dash(p) != nil || p.Position.Y > 57 || !w.waitingForReward() || g.Offer.Token == 0 {
		t.Fatal("party gate", p.Position)
	}
	for _, pos := range w.Areas[0].Path {
		if pos.Y > 57 {
			t.Fatal("trail crossed gate")
		}
	}
}
