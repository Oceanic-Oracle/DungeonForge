package simulation

import (
	"fmt"
	"reflect"
	"testing"

	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

const reaction = 5

const (
	closeRange = iota
	footwork
	withDash
	weakerArrows
)

type order struct {
	move, aim    p.Vec2
	attack, dash bool
}

type pilot struct {
	queue [reaction]order
	side  float32
}

func (b *pilot) decide(w *World, h *Player, room *d.Room, mode int) order {
	var target *Enemy
	pos := h.Position
	var threat p.Vec2
	for _, e := range w.Enemies {
		if e.Dead {
			continue
		}
		dist := pos.Distance(e.Position)
		if target == nil || dist < pos.Distance(target.Position) || dist == pos.Distance(target.Position) && e.ID < target.ID {
			target = e
		}
		if e.Kind == p.SkeletonWarrior && dist < 3.6 && (e.State == "attack" || e.State == "stun_attack" || e.State == "lunge") {
			away := pos.Sub(e.Position).Normalize()
			if e.State == "lunge" {
				away = e.Aim.Sub(e.Position).Normalize().Perp()
				if away.Dot(pos.Sub(e.Position)) < 0 {
					away = away.Mul(-1)
				}
			}
			threat = threat.Add(away)
		}
	}
	if target == nil {
		return order{}
	}
	delta := target.Position.Sub(pos)
	dir, dist := delta.Normalize(), delta.Length()
	def := config.Classes[h.Class]
	o := order{aim: dir, attack: dist < def.AttackRange+target.Radius}
	if mode == closeRange {
		if dist > 2.2 {
			o.move = dir
		}
		return o
	}
	center := room.Bounds.Center().Sub(pos)
	side := dir.Perp()
	if b.side == 0 {
		b.side = 1
	}
	if center.Dot(side)*b.side < -6 {
		b.side *= -1
	}
	side = side.Mul(b.side)
	if h.Class == p.Guardian {
		if dist > 1.55 {
			o.move = dir
		}
	} else {
		// Lead using only observed velocity, including our own movement during the delay.
		lead := target.Velocity.Mul(min(.55, dist/def.ProjectileSpeed+.16))
		o.aim = delta.Add(lead).Sub(h.Velocity.Mul(.16)).Normalize()
		forward := max(float32(-1), min(float32(1), (dist-8)/2))
		o.move = side.Mul(.85).Add(dir.Mul(forward))
	}
	var shot *Projectile
	for _, s := range w.Projectiles {
		rel := pos.Sub(s.Position)
		axis := s.Velocity.Normalize()
		if s.Hostile && rel.Dot(axis) > 0 && rel.Length() < 9 && absOpening(rel.Dot(axis.Perp())) < 1.6 && (shot == nil || s.ID < shot.ID) {
			shot = s
		}
	}
	if shot != nil {
		dodge := shot.Velocity.Normalize().Perp()
		if dodge.Dot(pos.Sub(shot.Position)) < 0 {
			dodge = dodge.Mul(-1)
		}
		o.move = dodge
		if h.Class == p.Guardian && target.Kind == p.SkeletonArcher {
			// Close diagonally through the volley instead of losing ground.
			o.move = dir.Add(dodge.Mul(.65))
		}
	}
	if threat.Length() > 0 {
		o.move = threat.Normalize()
	}
	if h.Class != p.Guardian || threat.Length() > 0 || shot != nil {
		// Turn along the wall when the intended escape leads into a corner.
		next := pos.Add(o.move.Normalize().Mul(2.4))
		if !room.Bounds.Contains(next) || !w.Dungeon.CanOccupy(next, config.PlayerRadius) {
			turn := o.move.Perp()
			if center.Dot(turn) < 0 {
				turn = turn.Mul(-1)
			}
			o.move = turn.Add(center.Normalize().Mul(.6))
		}
	}
	o.move = o.move.Normalize()
	o.dash = mode >= withDash && (threat.Length() > 0 || shot != nil && pos.Distance(shot.Position) < 6)
	return o
}

func absOpening(v float32) float32 { return max(v, -v) }
func sendMove(w *World, h *Player, move, aim p.Vec2) {
	checkStudy(w.ApplyInput(h.ID, p.Input{Sequence: h.Input.Sequence + 1, Move: move, Aim: aim}))
}
func issue(w *World, h *Player, k p.ActionKind) error {
	return w.ApplyAction(h.ID, p.Action{Kind: k, Sequence: h.LastActionSequence + 1})
}

type hall struct {
	entered, left, in, out, dashes int
	hits, damage                   [5]int
}

func (a *hall) count(heroes []*Player, enter bool) {
	for _, h := range heroes {
		if !h.Dead {
			if enter {
				a.entered++
				a.in += int(h.Resources.HP)
			} else {
				a.left++
				a.out += int(h.Resources.HP)
			}
		}
	}
}

type passage struct {
	walk, fight int
	rooms       [3]hall
	won, stuck  bool
}

func doorTo(world *d.Dungeon, from, to roomID) d.Door {
	for _, e := range world.Neighbors(from) {
		if e.To == to {
			return world.Opening(e)
		}
	}
	panic("missing door")
}
func (m *mazeStudy) springAfter(path []*d.Room) roomID {
	for _, v := range m.edges[path[len(path)-1].ID] {
		if m.springs[v] != "" {
			return v
		}
	}
	panic("missing spring")
}

func (m *mazeStudy) runOpening(t *testing.T, party []p.ClassID, branch, mode int) passage {
	w := layoutWorld(t, m.seed, m.layout)
	for i, c := range party {
		name := "Tester"
		if i > 0 {
			name += fmt.Sprint(i + 1)
		}
		checkStudy(w.AddPlayer(p.EntityID(i+1), name, c))
	}
	heroes := w.sortedPlayers()
	path := m.opening[branch]
	spring := m.springAfter(path)
	other := m.springs[m.springAfter(m.opening[1-branch])]
	expected := map[p.EntityID]p.Offer{}
	for _, h := range heroes {
		expected[h.ID] = w.rollOffer(h, other)
		if !reflect.DeepEqual(expected[h.ID], w.rollOffer(h, m.springs[spring])) {
			t.Fatal("different offers")
		}
	}
	var r passage
	prev := m.start
	for i := 0; i <= len(path); i++ {
		id := spring
		if i < len(path) {
			id = path[i].ID
		}
		room := w.Dungeon.Room(id)
		exit := doorTo(w.Dungeon, prev, id)
		entry := doorTo(w.Dungeon, id, prev)
		points := []p.Vec2{w.Dungeon.Room(prev).Bounds.Center(), exit.Position.Add(exit.Inward.Mul(2)), exit.Position, entry.Position, room.Bounds.Center()}
		index := map[p.EntityID]int{}
		for _, h := range heroes {
			index[h.ID] = 1
		}
		for ticks := 0; ; ticks++ {
			if ticks >= 900 {
				r.stuck = true
				return r
			}
			for _, h := range heroes {
				if h.Dead {
					continue
				}
				j := index[h.ID]
				// Retry a blocked approach to the exit via the clear center.
				if ticks == 150 && j == 1 {
					j = 0
				}
				for j < len(points)-1 && h.Position.Distance(points[j]) < .35 {
					j++
				}
				index[h.ID] = j
				dir := points[j].Sub(h.Position).Normalize()
				// A corner prop can also block the diagonal to the center.
				// Follow the nearer wall for a few steps before turning in.
				if j == 0 && ticks >= 180 && ticks < 186 {
					if absOpening(dir.X) > absOpening(dir.Y) {
						dir.Y = 0
					} else {
						dir.X = 0
					}
					dir = dir.Normalize().Mul(-1)
				} else if j == 0 && ticks >= 186 && ticks < 204 {
					if absOpening(dir.X) > absOpening(dir.Y) {
						dir.X = 0
					} else {
						dir.Y = 0
					}
					dir = dir.Normalize()
				}
				sendMove(w, h, dir, dir)
			}
			w.Step(config.FixedDelta)
			r.walk++
			if id == spring {
				if !room.Visited {
					continue
				}
				ready := true
				for _, h := range heroes {
					if h.Dead || h.Position.Distance(room.Bounds.Center()) > config.InteractionRange {
						ready = false
					}
				}
				if !ready {
					continue
				}
				for _, h := range heroes {
					checkStudy(issue(w, h, p.ActionFountain))
					if h.Offer.Token == 0 || !reflect.DeepEqual(h.Offer, expected[h.ID]) {
						t.Fatal("unexpected reward")
					}
				}
				r.won = true
				return r
			}
			if room.State == d.RoomActive {
				break
			}
		}
		a := &r.rooms[i]
		a.count(heroes, true)
		kinds := map[p.EntityID]p.EnemyKind{}
		for id, e := range w.Enemies {
			kinds[id] = e.Kind
			if branch == 1 && mode == weakerArrows && e.Kind == p.SkeletonArcher {
				e.Damage = 12
			}
		}
		w.onEnemyHit = func(src, target p.EntityID, loss float32) {
			var k int
			switch kinds[src] {
			case p.SkeletonWarrior:
				k = 0
			case p.SkeletonArcher:
				k = 1
			case p.SkeletonCleric:
				k = 2
			case p.BoneRat:
				k = 3
			case p.ExplodingSkull:
				k = 4
			default:
				t.Fatal("unknown damage source", src)
			}
			a.hits[k]++
			// Match hall.count even when blast falloff leaves fractional HP.
			hp := w.Players[target].Resources.HP
			a.damage[k] += int(hp+loss) - int(hp)
		}
		bots := make([]pilot, len(heroes))
		for tick := 0; tick < 3600 && room.State == d.RoomActive && !w.Defeat; tick++ {
			for j, h := range heroes {
				if h.Dead {
					continue
				}
				bot := &bots[j]
				o := bot.decide(w, h, room, mode)
				if mode != closeRange {
					slot := tick % reaction
					o, bot.queue[slot] = bot.queue[slot], o
				}
				sendMove(w, h, o.move, o.aim)
				if o.attack && h.AttackCooldown <= 0 && h.StunnedUntil <= w.Time {
					checkStudy(issue(w, h, p.ActionAttack))
				}
				if o.dash && h.DashCooldown <= 0 && issue(w, h, p.ActionDash) == nil {
					a.dashes++
				}
			}
			w.Step(config.FixedDelta)
			r.fight++
		}
		a.count(heroes, false)
		if a.in-a.out != a.damage[0]+a.damage[1]+a.damage[2]+a.damage[3]+a.damage[4] {
			t.Fatalf("unaccounted damage %+v", a)
		}
		if w.Defeat {
			return r
		}
		if room.State != d.RoomCleared {
			r.stuck = true
			return r
		}
		prev = id
	}
	panic("missing interaction")
}

func TestOpeningWalk(t *testing.T) {
	m := studyMaze(1)
	for branch := range m.opening {
		r := m.runOpening(t, auditClasses, branch, withDash)
		if !r.won || r.walk == 0 || r.fight == 0 {
			t.Fatal(r)
		}
	}
}

func TestOpeningResponse(t *testing.T) {
	m := studyMaze(17)
	w := layoutWorld(t, m.seed, m.layout)
	room := w.Dungeon.Room(m.start)
	h := &Player{Class: p.Guardian, Position: room.Bounds.Center()}
	e := &Enemy{ID: 100, Kind: p.SkeletonWarrior, Position: h.Position.Add(p.Vec2{X: 2}), State: "attack"}
	w.Enemies[e.ID] = e
	var bot pilot
	step := bot.decide(w, h, room, footwork)
	dash := bot.decide(w, h, room, withDash)
	if step.move.X >= 0 || step.dash || !dash.dash || step.move != dash.move {
		t.Fatal(step, dash)
	}
	e.State = "move"
	if o := bot.decide(w, h, room, withDash); o.move.X <= 0 || !o.attack || o.dash {
		t.Fatal(o)
	}
	for _, h.Class = range []p.ClassID{p.Ranger, p.Cleric} {
		if o := bot.decide(w, h, room, footwork); o.move.X >= 0 || o.move.Y == 0 {
			t.Fatal(o)
		}
	}
	if r := m.runOpening(t, []p.ClassID{p.Ranger}, 1, withDash); r.stuck {
		t.Fatal(r)
	}
}
