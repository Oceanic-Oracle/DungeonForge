package simulation

import (
	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestPartyPortals(t *testing.T) {
	g, err := d.GenerateMaze(872589530)
	if err != nil {
		t.Fatal(err)
	}
	w, err := NewWorldWithLayout(g.Seed, g.Layout)
	if err != nil {
		t.Fatal(err)
	}
	for i, cl := range []p.ClassID{p.Ranger, p.Cleric} {
		if err = w.AddPlayer(p.EntityID(i+1), string(cl), cl); err != nil {
			t.Fatal(err)
		}
	}
	h := w.Players[1]
	var sites [4]*d.Room
	for _, r := range w.Dungeon.AllRooms() {
		if r.Portal > 0 {
			sites[r.Portal] = r
		}
	}
	use := func(dest int) error {
		return w.ApplyAction(h.ID, p.Action{Kind: p.ActionPortal, Choice: dest, Sequence: h.LastActionSequence + 1})
	}
	origin := sites[1]
	// Walk into each room far from its portal. The first timer must keep
	// running when the party leaves or comes back before it finishes.
	enter := func(id int) {
		q := sites[id]
		h.RoomID, h.Position = q.ID, q.Bounds.Center().Add(p.Vec2{Y: 3})
		w.Step(config.FixedDelta)
		if !q.Visited {
			t.Fatal("failed room entry", id)
		}
	}
	enter(1)
	first := w.Tick
	h.Position = w.Dungeon.PortalPosition(origin)
	if w.portalAt(h) != 0 || use(0) == nil || use(2) == nil {
		t.Fatal("early or manual activation")
	}
	enter(2)
	enter(3)
	enter(1)
	h.Position = w.Dungeon.PortalPosition(origin)
	for w.Tick < first+3*p.TickRate-1 {
		w.Step(config.FixedDelta)
	}
	if w.Snapshot().ActivePortals != 0 || w.portalAt(h) != 0 {
		t.Fatal("early activation")
	}
	w.Step(config.FixedDelta)
	if w.Snapshot().ActivePortals != 2 || w.portalAt(h) != 1 || use(0) == nil || use(1) == nil || use(3) == nil {
		t.Fatal("wrong activation time or destination")
	}
	w.Step(config.FixedDelta)
	w.Step(config.FixedDelta)
	peer := w.Players[2].Position
	if w.Snapshot().ActivePortals != 14 || use(3) != nil || h.RoomID != sites[3].ID || w.Players[2].Position != peer || use(1) != nil {
		t.Fatal("party activation or direct selection failed")
	}
	h.Position = origin.Bounds.Center()
	if use(2) == nil {
		t.Fatal("used from fountain")
	}
	h.Position = w.Dungeon.PortalPosition(origin)
	w.Dungeon.Room("m01").State = d.RoomActive
	if use(2) == nil {
		t.Fatal("travel during battle")
	}
	w.Dungeon.Room("m01").State = d.RoomCleared
	h.Offer.Token = 1
	if use(2) == nil {
		t.Fatal("bypassed reward choice")
	}
	h.Offer.Token = 0
	for _, dest := range []int{2, 3, 1} {
		if use(dest) != nil || h.Position != w.Dungeon.PortalPosition(sites[dest]) || w.Snapshot().Players[0].Portal != dest || h.portalTick == 0 {
			t.Fatal("wrong destination", dest)
		}
	}
	if len(h.Used) > 0 || len(h.RewardHistory) > 0 || w.totals.Rooms > 0 {
		t.Fatal("travel granted rewards")
	}
}

func TestMimicReelsOverTime(t *testing.T) {
	w, h, room := expeditionFight(t, "mimic")
	h.Position = w.lure.Position.Add(p.Vec2{Y: 1})
	if err := w.awakenMimic(h, false); err != nil {
		t.Fatal(err)
	}
	e := w.mimic
	e.Position = room.Bounds.Center()
	h.Position = e.Position.Add(p.Vec2{Y: 7})
	w.beginDarkCast(e, p.MimicPull, h.Position, config.MimicTongueTicks)
	w.Tick = e.ImpactTick
	start := h.Position
	w.resolveDarkCasts()
	if e.State != p.MimicReel || h.Position != start {
		t.Fatal("instant pull")
	}
	w.Tick++
	w.resolveDarkCasts()
	if step := h.Position.Distance(start); step <= 0 || step > 1.1 {
		t.Fatal("reel step", step)
	}
	h.InvulnerableUntil = w.Time + 1
	w.Tick++
	w.resolveDarkCasts()
	if e.ImpactTick != 0 || e.captive != nil {
		t.Fatal("dash did not break tether")
	}
}

func TestNecromancerSickle(t *testing.T) {
	w, h, c, _ := graveFight(t)
	c.ImpactTick = 0
	c.HealCooldown = 3
	c.HP = c.MaxHP
	c.Position = w.Dungeon.Room(c.RoomID).Bounds.Center()
	h.Position = c.Position.Add(p.Vec2{Y: 4})
	w.updateNecromancer(c, h, config.FixedDelta)
	if c.State != p.SickleCast || c.ImpactTick-w.Tick != config.SickleCastTicks {
		t.Fatal(c.State)
	}
	w.Tick = c.ImpactTick
	w.resolveDarkCasts()
	if len(w.Projectiles) != 1 {
		t.Fatal("expected a single blade", len(w.Projectiles))
	}
	var q *Projectile
	for _, q = range w.Projectiles {
	}
	if q.Kind != p.SoulSickle || !q.Hostile {
		t.Fatal(q.Kind)
	}
	hp := h.Resources.HP
	for i := 0; i < p.TickRate && !q.sickle.returning; i++ {
		w.updateProjectiles(config.FixedDelta)
	}
	if !q.sickle.returning || h.Resources.HP != hp-q.Damage {
		t.Fatal("outward pass", q.Position, h.Resources.HP)
	}
	c.Position.X += 1
	for range p.TickRate {
		w.updateProjectiles(config.FixedDelta)
	}
	if len(w.Projectiles) != 0 || q.Position.Distance(c.Position) > .01 || h.Resources.HP != hp-2*q.Damage {
		t.Fatal("return pass", q.Position, h.Resources.HP)
	}
}

func TestSickleAgainstColumn(t *testing.T) {
	w, h, c, _ := graveFight(t)
	c.Position = w.Dungeon.Room(c.RoomID).Bounds.Center()
	h.Position = c.Position.Add(p.Vec2{Y: 3.26})
	w.Dungeon.Props = append(w.Dungeon.Props, d.Prop{Kind: d.Column, Position: c.Position.Add(p.Vec2{Y: 5}), Radius: 1})
	w.beginDarkCast(c, p.SickleCast, h.Position, 1)
	w.Tick++
	w.resolveDarkCasts()
	hp := h.Resources.HP
	for range p.TickRate {
		w.updateProjectiles(config.FixedDelta)
		for _, q := range w.Projectiles {
			if q.Position.Y > c.Position.Y+4.01 {
				t.Fatal("penetrated cover")
			}
		}
	}
	if hp-h.Resources.HP != c.Damage || len(w.Projectiles) != 0 {
		t.Fatal("duplicate hit at turnaround", hp-h.Resources.HP)
	}
}

func TestMimicFollowUp(t *testing.T) {
	w, h, _ := expeditionFight(t, "mimic")
	h.Position = w.lure.Position.Add(p.Vec2{Y: 1})
	if err := w.awakenMimic(h, false); err != nil {
		t.Fatal(err)
	}
	e := w.mimic
	h.Position = e.Position.Add(p.Vec2{Y: 5})
	w.Tick = e.ImpactTick
	w.resolveDarkCasts()
	if e.SwarmReadyTick-w.Tick != config.MimicRecoverTicks {
		t.Fatal("long recovery", e.SwarmReadyTick)
	}
	w.Tick = e.SwarmReadyTick
	w.updateMimic(e, h, config.FixedDelta)
	if e.State != p.MimicPull || e.ImpactTick-w.Tick != config.MimicTongueTicks {
		t.Fatal("missed bite did not lead into tongue", e.State)
	}
}

func TestPortalRepairsMinus644ArrivalAndRejectsImpossibleDestination(t *testing.T) {
	g, err := d.GenerateMaze(-644)
	if err != nil {
		t.Fatal(err)
	}
	w, err := NewWorldWithLayout(g.Seed, g.Layout)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.AddPlayer(1, "geometry", p.Ranger); err != nil {
		t.Fatal(err)
	}
	var source, dest *d.Room
	for _, r := range w.Dungeon.Rooms {
		if r.Portal > 0 {
			r.Visited = true
			r.State = d.RoomCleared
			w.portalReady[r.Portal] = 1
			if r.Portal == 2 {
				source = r
			}
			if r.Portal == 3 {
				dest = r
			}
		}
	}
	if source == nil || dest == nil || dest.ID != "m24" {
		t.Fatal("known portal site changed")
	}
	// Controlled discovery/timer fixture. The portal action and subsequent
	// World movement below are actual gameplay entry points.
	w.Tick = 2
	h := w.Players[1]
	h.RoomID = source.ID
	h.Position = w.Dungeon.PortalPosition(source)
	use := func(choice int) error {
		return w.ApplyAction(h.ID, p.Action{Kind: p.ActionPortal, Choice: choice, Sequence: h.LastActionSequence + 1})
	}
	if err = use(3); err != nil {
		t.Fatal(err)
	}
	land := w.Dungeon.PortalPosition(dest)
	if h.RoomID != dest.ID || h.Position != land || !w.Dungeon.CanOccupy(h.Position, config.PlayerRadius) {
		t.Fatalf("landed at invalid point %v", h.Position)
	}
	if err = w.ApplyInput(h.ID, p.Input{Sequence: 1, Move: p.Vec2{Y: 1}}); err != nil {
		t.Fatal(err)
	}
	w.Step(config.FixedDelta)
	if h.Position.Y <= land.Y || !w.Dungeon.CanOccupy(h.Position, config.PlayerRadius) {
		t.Fatal("cannot walk immediately after arrival")
	}
	// Still inside interaction range, return via actual action, then create
	// an impossible custom destination fixture without touching the source.
	if err = use(2); err != nil {
		t.Fatal(err)
	}
	oldPos, oldRoom, oldTick, oldInput, oldAttack, oldVelocity := h.Position, h.RoomID, h.portalTick, h.Input, h.AttackPending, h.Velocity
	w.Dungeon.Props = append(w.Dungeon.Props, d.Prop{Kind: d.Cage, Position: dest.Bounds.Center(), Radius: 30})
	if w.Dungeon.CanOccupy(w.Dungeon.PortalPosition(dest), config.PlayerRadius) {
		t.Fatal("impossible landing fixture failed")
	}
	if err = use(3); err == nil {
		t.Fatal("teleported to impossible arrival")
	}
	if h.Position != oldPos || h.RoomID != oldRoom || h.portalTick != oldTick || h.Input != oldInput || h.AttackPending != oldAttack || h.Velocity != oldVelocity {
		t.Fatal("rejected teleport changed hero motion or portal state")
	}
}
