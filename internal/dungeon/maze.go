package dungeon

import (
	"dungeonforge/internal/protocol"
	"fmt"
	"math/rand/v2"
	"slices"
)

const MazeVersion = 19

const (
	MinMazeRooms = 36
	MaxMazeRooms = 42
	minSprings   = 6
	maxSprings   = 7
)

// Keep the v11 altar/guardian selection stream exactly; v12 only changes
// the two boss-room environments and runtime entrance seals.
const mazeMorgravePlacementVersion = 11

// Version 2 only adds gates to springs. Keep every v1 random stream.
const mazeStreamVersion = 1

// Version 4 replaces only the final encounter. Preserve the v3 optional branch.
const mazeCurseVersion = 3

func GenerateMaze(seed int64) (Generation, error) { return generateMaze(seed, mazeLayout) }
func generateMaze(seed int64, build func(int64, int, int64) Layout) (Generation, error) {
	if seed == 0 {
		seed = 1
	}
	g := Generation{Seed: seed}
	for i := 0; i < maxAttempts; i++ {
		g.Attempt = i
		l := build(seed, i, seed)
		if _, err := CheckMaze(l); err != nil {
			g.Rejections = append(g.Rejections, err.Error())
			continue
		}
		g.Layout = l
		return g, nil
	}
	g.Fallback = true
	g.Layout = mazeLayout(42, 0, 42)
	if _, err := CheckMaze(g.Layout); err != nil {
		return g, fmt.Errorf("maze fallback: %w", err)
	}
	return g, nil
}

type cell struct{ x, y int }
type connection struct{ a, b cell }

var steps = []cell{{1, 0}, {0, 1}, {-1, 0}, {0, -1}}

func (a cell) add(b cell) cell { return cell{a.x + b.x, a.y + b.y} }

// Grow a spanning tree beyond the shared spring, then braid adjacent cells.
// Only the spring borders the extension. Rotations and reflection apply to the whole grid.
func mazeGrid(r *rand.Rand, classic bool) ([]cell, []connection, cell) {
	cells := []cell{{0, 0}, {0, 1}, {0, 2}, {1, 0}, {1, 1}, {1, 2}}
	var edges []connection
	for _, pair := range [][2]int{{0, 1}, {1, 2}, {0, 3}, {3, 4}, {4, 5}, {5, 2}} {
		edges = append(edges, connection{cells[pair[0]], cells[pair[1]]})
	}
	n, cols := 0, 0
	if classic {
		n, cols = 50+r.IntN(21), 6+r.IntN(4)
	} else {
		n = MinMazeRooms - altarCount - 1 + r.IntN(MaxMazeRooms-MinMazeRooms+1)
		cols = 5 + r.IntN(3)
	}
	offset := r.IntN(cols)
	var frontier []connection
	seen := map[cell]bool{}
	extend := func(a cell) {
		seen[a] = true
		for _, v := range steps {
			b := a.add(v)
			if !seen[b] && b.y >= 3 && b.x >= -offset && b.x < cols-offset && (b.y-3)*cols+b.x+offset < n-6 {
				frontier = append(frontier, connection{a, b})
			}
		}
	}
	// The first row is always full.
	extend(cells[2])
	for len(frontier) > 0 {
		i := r.IntN(len(frontier))
		e := frontier[i]
		frontier[i] = frontier[len(frontier)-1]
		frontier = frontier[:len(frontier)-1]
		if !seen[e.b] {
			cells = append(cells, e.b)
			edges = append(edges, e)
			extend(e.b)
		}
	}
	adj := map[cell][]cell{}
	connect := func(e connection) { adj[e.a] = append(adj[e.a], e.b); adj[e.b] = append(adj[e.b], e.a) }
	for _, e := range edges {
		connect(e)
	}
	for _, a := range cells[6:] {
		for _, v := range steps[:2] {
			b := a.add(v)
			if seen[b] && !slices.Contains(adj[a], b) && r.IntN(5) == 0 {
				e := connection{a, b}
				edges = append(edges, e)
				connect(e)
			}
		}
	}
	// A distant leaf can never cut off another branch.
	q := []cell{cells[0]}
	visited := map[cell]bool{cells[0]: true}
	var end cell
	for i := 0; i < len(q); i++ {
		a := q[i]
		if len(adj[a]) == 1 {
			end = a
		}
		for _, b := range adj[a] {
			if !visited[b] {
				visited[b] = true
				q = append(q, b)
			}
		}
	}
	return cells, edges, end
}

// MazeCurse uses canonical BFS order. CheckMaze visits the whole graph
// without expanding the final room. Removing a leaf cannot cut any path.
func (d *Dungeon) MazeCurse(seed int64) *Room {
	if !d.maze {
		return nil
	}
	var candidates []*Room
	for _, r := range d.AllRooms() {
		if r.Role != RoleCombat || len(r.Waves) != 0 || len(d.Neighbors(r.ID)) != 1 || slices.ContainsFunc(r.Spawns, func(s Spawn) bool { return s.Trait != "" }) {
			continue
		}
		candidates = append(candidates, r)
	}
	if len(candidates) == 0 {
		return nil
	}
	return candidates[stream(seed, 0, mazeCurseVersion, "maze/curse").IntN(len(candidates))]
}

const rat, skull = protocol.BoneRat, protocol.ExplodingSkull

var mazeLight = [][]protocol.EnemyKind{{rat, rat, rat}, {rat, rat, rat, rat}, {rat, rat, rat, rat, rat}, {rat, rat, skull}, {rat, rat, rat, skull}, {skull, skull}}
var mazeMedium = [][]protocol.EnemyKind{{rat, rat, rat, rat, skull}, {rat, rat, rat, rat, rat, skull}, {rat, rat, rat, skull, skull}, {rat, rat, rat, rat, skull, skull}, {protocol.Ghoul, rat, rat}, {protocol.Spirit, rat, rat}, {protocol.Spearman, protocol.Spearman}}
var mazeHeavy = [][]protocol.EnemyKind{{W, W, A}, {W, W, A, C}, {W, W, A, W}, {W, W, A, A}, {W, W, A, C, A}}
var hardGroup = []protocol.EnemyKind{W, W, A, C}

func mazeLayout(seed int64, attempt int, cosmetic int64) Layout {
	l := legacyRoleLayout(seed, attempt, cosmetic)
	l.placeCampaignRoles(seed, attempt)
	l.placeCampaignRoleWaves(seed, attempt)
	return l
}

// Build the accepted v18 geography, encounter budgets, rewards and horde
// cadence before performing the v19 campaign's private substitutions.
func legacyRoleLayout(seed int64, attempt int, cosmetic int64) Layout {
	l := patrolLayout(seed, attempt, cosmetic)
	l.varyEncounters(seed, attempt)
	l.assignRegions(seed)
	l.placeNecromancers(seed, attempt)
	l.placePartyEncounters(seed, attempt)
	l.shapeHalls(seed, attempt)
	l.placePortals()
	l.placeMazeHordes(seed, attempt)
	return l
}

func patrolLayout(seed int64, attempt int, cosmetic int64) Layout {
	return finishPatrol(mazeBase(seed, attempt, cosmetic), seed, attempt)
}

func finishPatrol(l Layout, seed int64, attempt int) Layout {
	l.addAltars(seed, attempt)
	// Keep mazeBase available for the historical v1-v10 wire-layout tests.
	// The main v11 route swaps the final encounter only after generating the
	// new side branch, so there is never a duplicated Morgrave.
	for _, r := range l.Rooms {
		if r.Role == RoleFinal {
			r.Spawns = []Spawn{{Kind: protocol.Lich, Position: r.Bounds.Center()}}
		}
	}
	l.styleBossArenas()
	l.placeSpearPatrols(seed, attempt)
	return l
}

func mazeBase(seed int64, attempt int, cosmetic int64) Layout {
	return buildMazeBase(seed, attempt, cosmetic, false)
}

func buildMazeBase(seed int64, attempt int, cosmetic int64, classic bool) Layout {
	rng := func(tag string) *rand.Rand { return stream(seed, attempt, mazeStreamVersion, "maze/"+tag) }
	topology := rng("grid")
	cells, edges, end := mazeGrid(topology, classic)
	axis := steps[topology.IntN(4)]
	side := axis
	side.x, side.y = -axis.y, axis.x
	if topology.IntN(2) == 0 {
		side.x, side.y = -side.x, -side.y
	}
	origin := cell{topology.IntN(7) - 3, topology.IntN(7) - 3}
	center := func(a cell) protocol.Vec2 {
		return protocol.Vec2{X: float32(origin.x+a.x*side.x+a.y*axis.x) * 30, Y: float32(origin.y+a.x*side.y+a.y*axis.y) * 30}
	}
	l := Layout{maze: true, Start: center(cells[0]), Doors: map[string]*Door{}}
	pool := slices.DeleteFunc(slices.Clone(cells[6:]), func(a cell) bool { return a == end })
	fountains := rng("springs")
	fountains.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	count := 0
	if classic {
		count = 11 + fountains.IntN(4)
	} else {
		count = minSprings - 1 + fountains.IntN(maxSprings-minSprings+1)
	}
	// Draw the same indices as v2, skipping the horde in the trait draw.
	hi := count + rng("waves").IntN(len(pool)-count)
	traits := rng("traits")
	ti := count + traits.IntN(len(pool)-count-1)
	if ti >= hi {
		ti++
	}
	degree := map[cell]int{}
	for _, e := range edges {
		degree[e.a]++
		degree[e.b]++
	}
	// Only change v2 assignments if every optional leaf would be special.
	leaf, ordinary := -1, -1
	for i, a := range pool {
		special := i < count || i == hi || i == ti
		if degree[a] == 1 {
			if !special {
				leaf = -1
				break
			}
			leaf = i
		} else if !special {
			ordinary = i
		}
	}
	if leaf >= 0 && ordinary >= 0 {
		pool[leaf], pool[ordinary] = pool[ordinary], pool[leaf]
	}
	rest := map[cell]bool{cells[2]: true}
	for _, a := range pool[:count] {
		rest[a] = true
	}
	horde, elite := pool[hi], pool[ti]
	// Budget fights rather than suppressing loot after a hidden threshold.
	// The opening guard, the horde and the elite already award three chests.
	heavy := make(map[cell]bool)
	if !classic {
		budget := 8 + rng("treasury").IntN(2)
		for i, a := range pool {
			if i >= count && i != hi && i != ti && len(heavy) < budget {
				heavy[a] = true
			}
		}
	}
	geometry, groups := rng("rooms"), rng("groups")
	variants := rng("formations")
	decor := stream(cosmetic, attempt, mazeStreamVersion, "maze/decor")
	rooms := map[cell]*Room{}
	for i, a := range cells {
		p := center(a)
		half := protocol.Vec2{X: float32(10 + geometry.IntN(3)), Y: float32(10 + geometry.IntN(3))}
		r := &Room{ID: protocol.RoomID(fmt.Sprintf("m%02d", i)), Name: catalog[geometry.IntN(len(catalog))].name, Bounds: Rect{Min: p.Sub(half), Max: p.Add(half)}, Role: RoleCombat, State: RoomIdle}
		rooms[a] = r
		l.Rooms = append(l.Rooms, r)
		var group []protocol.EnemyKind
		armored := false
		switch {
		case a == cells[0]:
			r.Name, r.Role, r.State, r.Visited = sanctuary.name, RoleStart, RoomCleared, true
		case rest[a]:
			r.Name, r.Role, r.State = spring.name, RoleRest, RoomCleared
			l.Fountains = append(l.Fountains, Fountain{ID: fmt.Sprintf("fountain_%d", len(l.Fountains)+1), Position: p})
			l.Props = append(l.Props, Prop{Kind: Basin, Position: p, Radius: 1.28})
		case a == end:
			r.Role = RoleFinal
			r.Spawns = []Spawn{{Kind: protocol.Morgrave, Position: p}}
		case a == horde:
			planWaves(r, seed, attempt, "maze/v1/points")
		case a == elite || a == cells[1]:
			group = hardGroup
		case a.y < 3:
			groups.IntN(2) // Preserve the v4 danger stream after the bypass.
			group = mazeLight[variants.IntN(len(mazeLight))]
		default:
			// Preserve the two v4 draws per room and their difficulty bands.
			tier := groups.IntN(5)
			choice := groups.IntN([5]int{2, 3, 2, 2, 2}[tier])
			options := mazeHeavy
			switch {
			case !classic && heavy[a]:
				armored = variants.IntN(5) == 0
			case !classic && tier >= 2:
				options = mazeMedium
			case !classic, tier == 0 || tier == 1 && choice < 2:
				options = mazeLight
			case tier == 1 || tier == 2 && choice == 0:
				options = mazeMedium
			default:
				armored = variants.IntN(5) == 0
			}
			group = options[variants.IntN(len(options))]
		}
		for j, k := range group {
			r.Spawns = append(r.Spawns, Spawn{Kind: k, Position: p.Add(slots[j]), Elite: armored && j == 0})
		}
		if a == elite {
			j := traits.IntN(3)
			r.Spawns[[]int{0, 2, 3}[j]].Trait = []protocol.Trait{protocol.BurningTrail, protocol.ThunderMark, protocol.Commander}[j]
		}
		corner := half.Sub(protocol.Vec2{X: 2, Y: 2})
		if decor.IntN(2) == 0 {
			corner.X = -corner.X
		}
		if decor.IntN(2) == 0 {
			corner.Y = -corner.Y
		}
		l.Props = append(l.Props, Prop{Kind: Brazier, Position: p.Add(corner), Radius: .35, Yaw: decor.Float32() * 6}, Prop{Kind: Cage, Position: p.Sub(corner), Radius: .6})
	}
	for _, e := range edges {
		l.link(rooms[e.a], rooms[e.b])
	}
	return l
}
