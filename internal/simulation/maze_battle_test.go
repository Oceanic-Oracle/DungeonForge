package simulation

import (
	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"fmt"
	"os"
	"strconv"
	"testing"
)

type battleSample struct {
	ticks, loss, timeout, roar, rush, exposed, ordinary, heavy, casts int
	damage, mana                                                      float32
	lichII, lichIII, lichCollapse                                     int
}

func (b *battleSample) bot(w *World, h *Player, interrupt bool) {
	if h.Dead {
		return
	}
	var target *Enemy
	k := w.king
	if k != nil {
		target = k.boss
	} else {
		for _, e := range w.Enemies {
			if e.Dead || (w.lich != nil && w.lich.Immune && e == w.lich.boss) {
				continue
			}
			dist := e.Position.Distance(h.Position)
			if target == nil || dist < target.Position.Distance(h.Position) || dist == target.Position.Distance(h.Position) && e.ID < target.ID {
				target = e
			}
		}
	}
	if l := w.lich; l != nil {
		for _, e := range w.Enemies {
			if e.Kind == p.LichPrison && !e.Dead && h.conditions[p.Root].Source == e.ID {
				target = e
				break
			}
			if e.Kind == p.LichCrystal && !e.Dead && l.Immune && (target == nil || target.Kind != p.LichPrison && (target.Kind != p.LichCrystal || e.Position.Distance(h.Position) < target.Position.Distance(h.Position))) {
				target = e
			}
		}
	}
	h.InputAge = 0
	h.Input.Move = p.Vec2{}
	if target == nil {
		return
	}
	delta := target.Position.Sub(h.Position)
	dir := delta.Normalize()
	h.Input.Aim = dir
	h.Aim = dir
	if delta.Length() > 2.2 {
		h.Input.Move = dir
	}
	if k != nil {
		if k.Action == p.Sweep && k.End-w.Tick <= 17 && kingSector(delta.Mul(-1), k.Direction) {
			h.Input.Move = dir.Mul(-1)
		}
		if (k.Action == p.KingHew || k.Action == p.HuntMark || k.Action == p.Pounce) && interrupt {
			side := k.Direction.Perp()
			v := delta.Dot(side)
			if v > 0 {
				side = side.Mul(-1)
			}
			if v < 1.6 && v > -1.6 {
				h.Input.Move = side
			}
		}
	}
	if l := w.lich; l != nil && interrupt {
		for _, z := range l.zones {
			if z.Kind != p.LichCurse && z.Kind != p.LichCollapse && z.Kind != p.LichReap && z.Kind != p.LichPrisonCast {
				continue
			}
			if h.Position.Distance(z.Position) >= z.Radius+.25 {
				continue
			}
			away := h.Position.Sub(z.Position).Normalize()
			if away == (p.Vec2{}) {
				away = l.Direction.Perp()
			}
			h.Input.Move = away
			break
		}
	}
	if delta.Length() >= config.Classes[h.Class].AttackRange+target.Radius {
		return
	}
	if h.AttackCooldown <= 0 {
		_ = w.ApplyAction(h.ID, p.Action{Kind: p.ActionAttack, Sequence: h.LastActionSequence + 1})
	}
	if w.Tick%6 != 0 {
		return
	}
	for _, slot := range auditKeys {
		if h.Skills[slot] == "" || h.Cooldowns[h.Skills[slot]] > 0 {
			continue
		}
		before := h.Resources
		if w.ApplyAction(h.ID, p.Action{Kind: p.ActionAbility, Sequence: h.LastActionSequence + 1, Slot: slot, HasAim: true, AimPoint: target.Position}) == nil {
			b.mana += before.Mana - h.Resources.Mana
			b.ordinary += before.Ordinary - h.Resources.Ordinary
			b.heavy += before.Heavy - h.Resources.Heavy
			b.casts++
			break
		}
	}
}

func (m *mazeStudy) battle(t *testing.T, party []p.ClassID, path []*d.Room, from roomID, j journey, interrupt, detail bool) battleSample {
	w := layoutWorld(t, m.seed, m.layout)
	for i, c := range party {
		id := p.EntityID(i + 1)
		name := "Tester"
		if i > 0 {
			name = fmt.Sprint(name, id)
		}
		checkStudy(w.AddPlayer(id, name, c))
		h := w.Players[id]
		buyStudy(w, h, j, 0, false)
		if detail {
			t.Log("start", m.seed, name, c, h.Resources, h.Skills, j.choices)
		}
	}
	var b battleSample
	heroes := w.sortedPlayers()
	for _, r := range path {
		room := w.Dungeon.Room(r.ID)
		for _, h := range heroes {
			h.Input.Move = p.Vec2{}
			if h.Dead {
				continue
			}
			pos := room.Bounds.Center().Add(p.Vec2{Y: 6})
			if room.Role != d.RoleFinal {
				for _, e := range w.Dungeon.Neighbors(room.ID) {
					if e.To == from {
						g := w.Dungeon.Opening(e)
						pos = g.Position.Add(g.Inward.Mul(2))
						break
					}
				}
			}
			h.Position = pos
			h.RoomID = room.ID
			break
		}
		w.updateRoomActivation()
		if room.State != d.RoomActive {
			t.Fatalf("activation %d %s", m.seed, r.ID)
		}
		for tick := 0; tick < 3600 && room.State == d.RoomActive && !w.Defeat; tick++ {
			if k := w.king; k != nil {
				if k.Action == p.Roar {
					b.roar = 1
				}
				if k.Action == p.Exposed {
					b.exposed = 1
				}
				if k.Action == p.Pounce {
					b.rush = 1
				}
			}
			if l := w.lich; l != nil {
				if l.Phase >= 2 {
					b.lichII = 1
				}
				if l.Phase >= 3 {
					b.lichIII = 1
				}
				if l.collapsed > 0 {
					b.lichCollapse = 1
				}
			}
			for _, h := range heroes {
				b.bot(w, h, interrupt)
			}
			w.Step(config.FixedDelta)
			b.ticks++
			for _, hit := range w.HitEffects {
				if hit.Tick == w.Tick && w.Players[hit.TargetID] != nil {
					b.damage += hit.Damage
				}
			}
		}
		if w.Defeat {
			b.loss = 1
			break
		}
		if room.State != d.RoomCleared {
			b.timeout = 1
			break
		}
		from = r.ID
	}
	return b
}

func TestMazeBattles(t *testing.T) {
	if os.Getenv("DF_MAZE") == "" {
		t.Skip("DF_MAZE=first seed")
	}
	first, err := strconv.Atoi(os.Getenv("DF_MAZE"))
	checkStudy(err)
	count := 1
	if os.Getenv("DF_COUNT") != "" {
		n, err := strconv.Atoi(os.Getenv("DF_COUNT"))
		checkStudy(err)
		count = min(20, n)
	}
	parties := [][]p.ClassID{{p.Guardian}, {p.Ranger}, {p.Cleric}, {p.Guardian, p.Ranger}, auditClasses}
	for i, party := range parties {
		var rows [7][]battleSample
		for seed := first; seed < first+count; seed++ {
			m := studyMaze(int64(seed))
			record := func(k int, v battleSample) {
				rows[k] = append(rows[k], v)
				if count == 1 {
					t.Log("sample", i, k, v)
				}
			}
			for k, path := range m.opening {
				record(k, m.battle(t, party, path, m.start, journey{}, false, false))
			}
			prev := m.start
			for _, r := range m.opening[1] {
				record(2, m.battle(t, party, []*d.Room{r}, prev, journey{}, false, false))
				prev = r.ID
			}
			for k, mode := range []string{"short", "full"} {
				j := m.walk(mode)
				for a := 0; a < 2; a++ {
					record(3+2*k+a, m.battle(t, party, []*d.Room{(*d.Dungeon)(&m.layout).Room(m.final)}, "", j, a == 0, a == 0))
				}
			}
		}
		for k, row := range rows {
			var sum [14]float64
			for _, x := range row {
				for col, v := range []float64{float64(x.loss), float64(x.timeout), float64(x.ticks) / 30, float64(x.damage), float64(x.mana), float64(x.ordinary), float64(x.heavy), float64(x.casts), float64(x.roar), float64(x.rush), float64(x.exposed), float64(x.lichII), float64(x.lichIII), float64(x.lichCollapse)} {
					sum[col] += v
				}
			}
			n := float64(len(row))
			t.Logf("|%d %d|%d/%.0f/%.0f/%.0f|%.1f/%.1f|%.1f/%.1f/%.1f/%.1f|%.0f/%.0f/%.0f|lich %.0f/%.0f/%.0f|", i, k, len(row), n-sum[0]-sum[1], sum[0], sum[1], sum[2]/n, sum[3]/n, sum[4]/n, sum[5]/n, sum[6]/n, sum[7]/n, sum[8], sum[9], sum[10], sum[11], sum[12], sum[13])
		}
	}
}
