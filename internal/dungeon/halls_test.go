package dungeon

import (
	"slices"
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

func TestFormationCosts(t *testing.T) {
	for budget, pool := range fieldGroups {
		for _, kinds := range pool {
			var group []Spawn
			for _, k := range kinds {
				if k == fieldSlot {
					k = p.Spirit
				}
				group = append(group, Spawn{Kind: k})
			}
			g, err := groupDanger(group)
			if err != nil || g.Total() != budget {
				t.Fatalf("formation %v: got %d, want %d", kinds, g.Total(), budget)
			}
		}
	}
}

func TestMazeVariety(t *testing.T) {
	var old [3]int
	var current [3][3]int
	var independent [3]int
	var total, columns, halls, diagonal, passages int
	var least = [3]int{100, 100, 100}
	minSide, maxSide := float32(100), float32(0)
	for seed := int64(1); seed <= 128; seed++ {
		g, err := GenerateMaze(seed)
		if err != nil || g.Fallback {
			t.Fatal(seed, err, g.Rejections)
		}
		before := patrolLayout(seed, g.Attempt, seed)
		count := [3]int{}
		for i, r := range g.Layout.Rooms {
			if i < 6 || r.Role != RoleCombat {
				continue
			}
			total++
			size := r.Bounds.Max.Sub(r.Bounds.Min)
			minSide = min(minSide, size.X, size.Y)
			maxSide = max(maxSide, size.X, size.Y)
			countCols := 0
			for j, col := range g.Layout.Props {
				if col.Kind != Column || !r.Bounds.Contains(col.Position) {
					continue
				}
				countCols++
				for _, prop := range g.Layout.Props[:j] {
					if prop.Overlaps(col.Position, col.Radius) {
						t.Fatal("overlapping columns", seed, r.ID)
					}
				}
			}
			if countCols > 0 {
				if countCols != 2 && countCols != 4 {
					t.Fatal(seed, r.ID, countCols)
				}
				halls++
				columns += countCols
			}
			has := func(spawns []Spawn, k p.EnemyKind) bool {
				return slices.ContainsFunc(spawns, func(s Spawn) bool { return s.Kind == k })
			}
			for j, k := range []p.EnemyKind{p.Spirit, p.Ghoul, spear} {
				// Count a room at most once per specialist, even if several
				// waves in that room field the same kind.
				present := func(size int) bool {
					return has(r.PartySpawns(size), k) || slices.ContainsFunc(r.Waves, func(w Wave) bool {
						return slices.Contains(w.ForParty(size), k)
					})
				}
				if has(before.Rooms[i].Spawns, k) {
					old[j]++
				}
				if present(1) {
					count[j]++
				}
				for n := 1; n <= 3; n++ {
					if present(n) {
						current[n-1][j]++
					}
				}
			}
			for j, k := range []p.EnemyKind{W, A, C} {
				if has(r.Spawns, k) && !slices.ContainsFunc(r.Spawns, func(s Spawn) bool { return s.Kind != k && (s.Kind == W || s.Kind == A || s.Kind == C) }) {
					independent[j]++
				}
			}
			for n := 1; n <= 3; n++ {
				ghouls, control := 0, 0
				for _, s := range r.PartySpawns(n) {
					if s.Kind == p.Ghoul {
						ghouls++
					}
					if s.Kind == spear || s.Kind == p.Spirit {
						control++
					}
				}
				if ghouls > 2 || control > 1 && !(len(r.Spawns) == 2 && r.Spawns[0].Kind == spear && r.Spawns[1].Kind == spear) {
					t.Fatal("stacked specialist", seed, r.ID, n)
				}
			}
		}
		for j, n := range count {
			least[j] = min(least[j], n)
		}
		for _, c := range g.Layout.Corridors {
			passages++
			if c.ShiftX != 0 || c.ShiftY != 0 {
				diagonal++
			}
		}
	}
	t.Logf("%d rooms, spirit/ghoul/spear before %v, now 1-3 %v, least per solo map %v, independent W/A/C %v, %d columns in %d halls, sides %.0f-%.0f, %d/%d diagonals", total, old, current, least, independent, columns, halls, minSide, maxSide, diagonal, passages)
	for i := range least {
		if least[i] < 1 || current[0][i] < total/10 || independent[i] < 100 {
			t.Fatal("missing variety", i)
		}
	}
	if halls < total/4 || diagonal < passages/4 || minSide > 16 || maxSide < 26 {
		t.Fatal("layout variation lost")
	}
}

func TestHallPassageWalkAndCover(t *testing.T) {
	for _, seed := range []int64{1, 6, 15, 42, 99, 9079} {
		g, err := GenerateMaze(seed)
		if err != nil {
			t.Fatal(err)
		}
		d, err := g.Layout.NewDungeon()
		if err != nil {
			t.Fatal(err)
		}
		data, _, err := d.Public().Encode()
		if err != nil {
			t.Fatal(err)
		}
		client, err := DecodeMap(data)
		if err != nil {
			t.Fatal(err)
		}
		for _, world := range []*Dungeon{d, client} {
			for _, tr := range world.Transitions {
				a, b := world.Doors[tr.Exit], world.Doors[tr.Entry]
				if a.Position.Distance(b.Position) < 6 {
					t.Fatal("short passage", seed, tr)
				}
				start, end := a.Position.Add(a.Inward), b.Position.Add(b.Inward)
				for _, step := range [][2]p.Vec2{{start, end}, {end, start}} {
					if got := world.Move(step[0], step[1].Sub(step[0]), config.PlayerRadius); got.Distance(step[1]) > .01 {
						t.Fatal("blocked traversal", seed, tr, step, got)
					}
				}
				a.Closed = true
				if world.CanOccupy(a.Position, config.PlayerRadius) || world.LineClear(start, end) {
					t.Fatal("gate leak", tr)
				}
				a.Closed = false
			}
			for _, prop := range world.Props {
				if prop.Kind != Column {
					continue
				}
				v := p.Vec2{X: 1.75}
				if world.CanOccupy(prop.Position, config.PlayerRadius) || world.LineClear(prop.Position.Sub(v), prop.Position.Add(v)) {
					t.Fatal("column did not provide cover", prop)
				}
			}
		}
		m := d.Public()
		m.Corridors[0].ShiftX, m.Corridors[0].ShiftY = 1, 1
		if _, err := m.Install(); err == nil {
			t.Fatal("accepted invalid passage shear")
		}
		m = d.Public()
		m.Rooms[0].Bounds.ShiftX = 1
		if _, err := m.Install(); err == nil {
			t.Fatal("accepted sloping room")
		}
	}
}
