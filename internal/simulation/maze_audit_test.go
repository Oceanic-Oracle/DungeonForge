package simulation

import (
	"cmp"
	"fmt"
	"math/rand"
	"os"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"testing"

	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

type roomID = p.RoomID
type mazeStudy struct {
	seed                int64
	layout              d.Layout
	edges               map[roomID][]roomID
	hints               map[roomID]p.Threshold
	springs             map[roomID]string
	scores              map[roomID]int
	start, final, curse roomID
	opening             [2][]*d.Room
}

func checkStudy(err error) {
	if err != nil {
		panic(err)
	}
}
func studyMaze(seed int64) *mazeStudy {
	g, err := d.GenerateMaze(seed)
	checkStudy(err)
	m := &mazeStudy{seed: seed, layout: g.Layout, edges: map[roomID][]roomID{}, hints: map[roomID]p.Threshold{}, springs: map[roomID]string{}, scores: map[roomID]int{}}
	a := (*d.Dungeon)(&m.layout)
	m.start = a.FindRoom(a.Start)
	m.curse = a.MazeCurse(seed).ID
	m.opening[0], m.opening[1], err = a.OpeningPaths()
	checkStudy(err)
	for _, f := range a.Fountains {
		m.springs[a.FindRoom(f.Position)] = f.ID
	}
	for _, r := range a.Rooms {
		if r.Role == d.RoleFinal {
			m.final = r.ID
		}
		// Order exits by physical position, independent of room labels.
		es := a.Neighbors(r.ID)
		slices.SortFunc(es, func(x, y d.Transition) int {
			u, v := a.Opening(x).Position, a.Opening(y).Position
			if u.X != v.X {
				return cmp.Compare(u.X, v.X)
			}
			return cmp.Compare(u.Y, v.Y)
		})
		for _, e := range es {
			m.edges[r.ID] = append(m.edges[r.ID], e.To)
		}
		z, err := r.PartyDanger(1) // this route scout is solo
		checkStudy(err)
		b := uint8(1)
		if z.Band == d.Medium {
			b = 2
		} else if z.Band == d.High {
			b = 3
		}
		m.hints[r.ID] = p.Threshold{Bones: b, Horde: z.Horde, Blood: r.ID == m.curse}
		m.scores[r.ID] = z.Score
	}
	return m
}

type doorOption struct {
	from, to roomID
	depth    int
	hint     p.Threshold
}

func (o doorOption) rank(care bool) int {
	if !care {
		return o.depth
	}
	cost := o.depth + 2*int(o.hint.Bones)
	if o.hint.Blood {
		cost++
	}
	if o.hint.Horde {
		cost++
	}
	return cost
}

type journey struct {
	path                            []roomID
	fights, heavy, skipped, returns int
	choices                         []string
	at                              []int
	dealAt                          int
}

func (j *journey) enter(m *mazeStudy, id roomID, seen map[roomID]bool) {
	j.path = append(j.path, id)
	if seen[id] || id == m.final {
		return
	}
	seen[id] = true
	if f := m.springs[id]; f != "" {
		j.choices = append(j.choices, f)
		j.at = append(j.at, j.fights)
	}
	if m.scores[id] > 0 {
		j.fights++
	}
	if id == m.curse {
		j.dealAt = len(j.choices)
	}
}

// Only opened links and threshold signals are provided to the explorer.
func frontier(here roomID, seen map[roomID]bool, edges map[roomID][]roomID, hints map[roomID]p.Threshold) ([]doorOption, map[roomID]roomID) {
	q := []roomID{here}
	parent := map[roomID]roomID{here: ""}
	dist := map[roomID]int{}
	var options []doorOption
	for i := 0; i < len(q); i++ {
		u := q[i]
		for _, v := range edges[u] {
			if !seen[v] {
				options = append(options, doorOption{u, v, dist[u], hints[v]})
				continue
			}
			if _, ok := parent[v]; !ok {
				parent[v] = u
				dist[v] = dist[u] + 1
				q = append(q, v)
			}
		}
	}
	return options, parent
}
func pickDoor(opts []doorOption, care bool, rng *rand.Rand) doorOption {
	best := 9999
	var ties []doorOption
	for _, o := range opts {
		v := o.rank(care)
		if v < best {
			best = v
			ties = nil
		}
		if v == best {
			ties = append(ties, o)
		}
	}
	return ties[rng.Intn(len(ties))]
}

var modes = []string{"short", "blind", "care", "full"}

func (m *mazeStudy) walk(mode string) journey {
	rng := rand.New(rand.NewSource(m.seed + 230000))
	j := journey{dealAt: -1}
	seen, passed := map[roomID]bool{}, map[roomID]bool{}
	here := m.start
	j.enter(m, here, seen)
	// Reverse BFS is confined to the omniscient benchmark.
	next := map[roomID]roomID{}
	if mode == "short" {
		q := []roomID{m.final}
		next[m.final] = ""
		for i := 0; i < len(q); i++ {
			for _, v := range m.edges[q[i]] {
				if _, ok := next[v]; !ok {
					q = append(q, v)
					next[v] = q[i]
				}
			}
		}
	}
	for here != m.final {
		opts, parent := frontier(here, seen, m.edges, m.hints)
		var pick doorOption
		switch mode {
		case "short":
			pick = doorOption{from: here, to: next[here]}
		case "full":
			if len(seen) < len(m.edges)-1 {
				opts = slices.DeleteFunc(opts, func(o doorOption) bool { return o.to == m.final })
			}
			pick = pickDoor(opts, false, rng)
		default:
			pick = pickDoor(opts, mode == "care", rng)
		}
		// Count distinct local heavy alternatives left behind at a decision.
		for _, v := range m.edges[here] {
			if !seen[v] && v != pick.to && m.hints[v].Bones == 3 {
				passed[v] = true
			}
		}
		var back []roomID
		for u := pick.from; u != here; u = parent[u] {
			back = append(back, u)
		}
		slices.Reverse(back)
		j.path = append(j.path, back...)
		here = pick.to
		j.enter(m, here, seen)
	}
	delete(passed, m.final)
	for id, h := range m.hints {
		if id != m.final && h.Bones == 3 {
			if !seen[id] {
				j.heavy++
			}
			if passed[id] {
				j.skipped++
				if seen[id] {
					j.returns++
				}
			}
		}
	}
	return j
}

func buyStudy(w *World, h *Player, j journey, strategy int, deal bool) int {
	rng := rand.New(rand.NewSource(w.seed))
	third := 0
	for i := 0; i <= len(j.choices); i++ {
		if deal && i == j.dealAt {
			w.curse.Open = true
			h.Position = w.curse.Position
			h.RoomID = w.curse.Room
			if offer := w.dealFor(h); offer.Token != 0 {
				checkStudy(w.chooseDeal(h, p.Action{Choice: 1, OfferToken: offer.Token}))
			}
		}
		if i == len(j.choices) {
			break
		}
		h.Offer = w.rollOffer(h, j.choices[i])
		cards := h.Offer.Choices
		best := 0
		for k, c := range cards {
			if auditRank(c, len(h.Skills) == 3, strategy) < auditRank(cards[best], len(h.Skills) == 3, strategy) {
				best = k
			}
		}
		if strategy == 2 {
			best = rng.Intn(len(cards))
		}
		a := p.Action{Choice: best + 1, OfferToken: h.Offer.Token}
		if cards[best].Skill != "" {
			a.Slot = auditKeys[len(h.Skills)%3]
		}
		checkStudy(w.ChooseUpgrade(h.ID, a))
		if third == 0 && len(h.Skills) == 3 {
			third = i + 1
		}
	}
	return third
}

type buildStudy struct {
	slots, third, left int
	hp                 float32
	accepted           bool
}

func (m *mazeStudy) build(j journey, c p.ClassID, s int, deal bool) buildStudy {
	w := newWorld(m.seed, (*d.Dungeon)(&m.layout))
	if deal {
		w.EnableCurse(true)
	}
	checkStudy(w.AddPlayer(1, "Tester", c))
	h := w.Players[1]
	n := buyStudy(w, h, j, s, deal)
	left := 0
	if n > 0 {
		left = j.fights - j.at[n-1]
	}
	return buildStudy{len(h.Skills), n, left, h.Resources.MaxHP, h.deal.Accepted}
}

type routeStudy struct {
	j      journey
	builds [9][2]buildStudy
}
type seedStudy struct {
	routes              [4]routeStudy
	direct, peak, total int
	bypass              []int
	meters              [2]int
}

func (m *mazeStudy) measure() seedStudy {
	var a seedStudy
	a.direct = m.scores[m.opening[0][0].ID]
	world := (*d.Dungeon)(&m.layout)
	for i, branch := range m.opening {
		prev := world.Room(m.start).Bounds.Center()
		for _, r := range branch {
			a.meters[i] += int(prev.Distance(r.Bounds.Center()))
			prev = r.Bounds.Center()
		}
		for _, v := range m.edges[branch[len(branch)-1].ID] {
			if m.springs[v] != "" {
				a.meters[i] += int(prev.Distance(world.Room(v).Bounds.Center()))
			}
		}
	}
	for _, r := range m.opening[1] {
		v := m.scores[r.ID]
		a.bypass = append(a.bypass, v)
		a.total += v
		a.peak = max(a.peak, v)
	}
	for k, mode := range modes {
		r := &a.routes[k]
		r.j = m.walk(mode)
		for i, c := range auditClasses {
			for s := 0; s < 3; s++ {
				pair := &r.builds[3*i+s]
				pair[0] = m.build(r.j, c, s, false)
				if r.j.dealAt >= 0 {
					pair[1] = m.build(r.j, c, s, true)
				}
			}
		}
	}
	// Confirm both branches independently lead to identical first offers.
	for _, c := range auditClasses {
		var first p.Offer
		for i, path := range m.opening {
			w := newWorld(m.seed, (*d.Dungeon)(&m.layout))
			checkStudy(w.AddPlayer(1, "Tester", c))
			var f string
			for _, v := range m.edges[path[len(path)-1].ID] {
				if m.springs[v] != "" {
					f = m.springs[v]
				}
			}
			o := w.rollOffer(w.Players[1], f)
			if f == "" || i == 1 && !reflect.DeepEqual(first, o) {
				panic("opening reward mismatch")
			}
			first = o
		}
	}
	return a
}

type series []int

func (s series) quant() string {
	if len(s) == 0 {
		return "-"
	}
	slices.Sort(s)
	return fmt.Sprintf("%d/%d/%d", s[(len(s)-1)/10], s[(len(s)-1)/2], s[(9*len(s)-1)/10])
}
func reportMaze(t *testing.T, first int, all []seedStudy) {
	var direct, peak, total, n, each series
	var meters [2]series
	viol, more := 0, 0
	for _, a := range all {
		for i, v := range a.meters {
			meters[i] = append(meters[i], v)
		}
		direct = append(direct, a.direct)
		peak = append(peak, a.peak)
		total = append(total, a.total)
		n = append(n, len(a.bypass))
		each = append(each, a.bypass...)
		if a.direct <= a.peak {
			viol++
		}
		if a.total > a.direct {
			more++
		}
	}
	t.Log("opening direct/each/peak/sum/n violations greater", direct.quant(), each.quant(), peak.quant(), total.quant(), n.quant(), viol, more, len(each))
	t.Log("meters", meters[0].quant(), meters[1].quant(), "ranges", direct[0], direct[len(direct)-1], each[0], each[len(each)-1], total[0], total[len(total)-1])
	for k, mode := range modes {
		var fights, choices, steps series
		six, twelve, miss, skip, ret, curse, lo, hi := 0, 0, 0, 0, 0, 0, 0, 0
		for i, a := range all {
			j := a.routes[k].j
			fights = append(fights, j.fights)
			choices = append(choices, len(j.at))
			steps = append(steps, len(j.path)-1)
			if len(j.at) >= 6 {
				six++
			}
			if len(j.at) >= 12 {
				twelve++
			}
			if j.dealAt >= 0 {
				curse++
			}
			miss += j.heavy
			skip += j.skipped
			ret += j.returns
			if j.fights < fights[lo] {
				lo = i
			}
			if j.fights > fights[hi] {
				hi = i
			}
		}
		t.Log(mode, fights.quant(), choices.quant(), steps.quant(), six, twelve, miss, skip, ret, curse)
		if mode == "blind" || len(all) == 1 {
			for _, i := range []int{lo, hi} {
				j := all[i].routes[k].j
				t.Log(first+i, j.fights, len(j.at), j.path)
				if lo == hi {
					break
				}
			}
		}
		for b := 0; b < 9; b++ {
			var slots [4]int
			var third, left series
			play, accepted, delta, hp := 0, 0, 0, 0
			for _, a := range all {
				x, y := a.routes[k].builds[b][0], a.routes[k].builds[b][1]
				slots[x.slots]++
				if x.third > 0 {
					third = append(third, x.third)
					left = append(left, x.left)
					if x.left >= 3 {
						play++
					}
				}
				if y.accepted {
					accepted++
					hp += int(y.hp - x.hp)
					if y.slots == 3 {
						delta++
					}
					if x.slots == 3 {
						delta--
					}
				}
			}
			t.Logf("|%s %d|%d/%d/%d/%d|%s|%s|%.2f/%.2f|%d/%d/%d|", mode, b, slots[0], slots[1], slots[2], slots[3], third.quant(), left.quant(), 100*float64(play)/float64(len(all)), 100*float64(play)/float64(max(1, slots[3])), accepted, delta, hp)
		}
	}
}
func TestMazeAudit(t *testing.T) {
	if os.Getenv("DF_MAZE") == "" {
		t.Skip("DF_MAZE=first seed")
	}
	first, err := strconv.Atoi(os.Getenv("DF_MAZE"))
	checkStudy(err)
	count := 1
	if v := os.Getenv("DF_COUNT"); v != "" {
		count, err = strconv.Atoi(v)
		checkStudy(err)
	}
	if count < 1 || first < 1 {
		t.Fatal("positive range required")
	}
	all := make([]seedStudy, count)
	var wg sync.WaitGroup
	for i := 0; i < min(8, count); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := i; j < count; j += 8 {
				all[j] = studyMaze(int64(first + j)).measure()
			}
		}()
	}
	wg.Wait()
	reportMaze(t, first, all)
}
