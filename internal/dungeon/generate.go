package dungeon

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math/rand/v2"

	"dungeonforge/internal/protocol"
)

// v5 changes only the multi-player horde roster; layoutStreamVersion stays fixed.
const GeneratorVersion = 5

// Keep v2 geometry, groups, decor and horde streams identical.
const layoutStreamVersion = 2
const maxAttempts = 16

type Generation struct {
	Layout     Layout
	Seed       int64
	Attempt    int
	Fallback   bool
	Rejections []string
}

// Catalog order is part of the generator version. Dimensions are half-extents in metres.
type module struct {
	name         string
	width, depth [2]int
	obstacle     PropKind
}

var catalog = []module{
	{"Галерея", [2]int{10, 12}, [2]int{8, 9}, Cage},
	{"Склеп", [2]int{9, 10}, [2]int{9, 11}, Sarcophagus},
	{"Караульная", [2]int{9, 11}, [2]int{8, 10}, Cage},
}
var sanctuary = module{"Приют", [2]int{8, 9}, [2]int{6, 7}, Cage}
var spring = module{"Тихий источник", [2]int{7, 9}, [2]int{6, 7}, Cage}
var finale = module{"Тронный зал", [2]int{12, 14}, [2]int{11, 13}, Sarcophagus}

const (
	W = protocol.SkeletonWarrior
	A = protocol.SkeletonArcher
	C = protocol.SkeletonCleric
)

// Candidate groups by stage, in stable selection order.
var encounters = [][][]protocol.EnemyKind{
	{{W}}, {{A}, {W}}, {{C}, {A}, {W, W}}, {{W, W, A}, {W, A, C}}, {{W, W, A, C}, {W, A, A, C}}, {{W, W, A, A, C}, {W, W, W, A, C}},
}
var lastGroup = []protocol.EnemyKind{W, W, A, A, A, C}
var slots = []protocol.Vec2{{X: -3}, {X: 3, Y: 1}, {X: -4, Y: 4}, {X: 4, Y: 4}, {Y: 5}, {Y: 2}}

const passageLength = 8
const passageHalfWidth = 2

func stream(seed int64, attempt, index int, purpose string) *rand.Rand {
	var key [32]byte
	for i, n := range []uint64{layoutStreamVersion, uint64(seed), uint64(attempt), uint64(index)} {
		binary.BigEndian.PutUint64(key[i*8:], n)
	}
	hash := sha256.Sum256(append(key[:], purpose...))
	return rand.New(rand.NewPCG(binary.BigEndian.Uint64(hash[:8]), binary.BigEndian.Uint64(hash[8:16])))
}

func Generate(seed int64) (Generation, error) { return generate(seed, assemble, StandardLayout) }
func generate(seed int64, build func(int64, int) Layout, fallback func() Layout) (Generation, error) {
	if seed == 0 {
		seed = 1
	}
	g := Generation{Seed: seed}
	for i := 0; i < maxAttempts; i++ {
		g.Attempt = i
		l := build(seed, i)
		if err := validateCandidate(l, false); err != nil {
			g.Rejections = append(g.Rejections, err.Error())
			continue
		}
		g.Layout = l
		return g, nil
	}
	g.Layout = fallback()
	g.Fallback = true
	if err := validateCandidate(g.Layout, true); err != nil {
		return g, fmt.Errorf("invalid fallback: %w", err)
	}
	return g, nil
}

func assemble(seed int64, attempt int) Layout {
	d := &Dungeon{Doors: make(map[string]*Door)}
	add := func(m module, role RoomRole, group []protocol.EnemyKind) {
		i := len(d.Rooms)
		geometry := stream(seed, attempt, i, "geometry")
		size := func(v [2]int) float32 { return float32(v[0] + geometry.IntN(v[1]-v[0]+1)) }
		w, h := size(m.width), size(m.depth)
		y := -h
		if i > 0 {
			y = d.Rooms[i-1].Bounds.Max.Y + passageLength
		}
		r := &Room{ID: protocol.RoomID(fmt.Sprintf("r%02d", i)), Name: m.name, Role: role, State: RoomCleared, Visited: i == 0, Bounds: Rect{Min: protocol.Vec2{X: -w, Y: y}, Max: protocol.Vec2{X: w, Y: y + 2*h}}}
		center := r.Bounds.Center()
		gate := func(suffix string, y float32, closed bool) string {
			id := string(r.ID) + suffix
			d.Doors[id] = &Door{ID: id, Width: 2 * passageHalfWidth, Position: protocol.Vec2{Y: y}, Closed: closed}
			r.DoorIDs = append(r.DoorIDs, id)
			return id
		}
		if i > 0 {
			prev := d.Rooms[i-1]
			e := Transition{From: prev.ID, To: r.ID, Corridor: i - 1}
			if len(prev.DoorIDs) > 0 {
				e.Exit = prev.DoorIDs[len(prev.DoorIDs)-1]
			}
			if r.Combat() {
				e.Entry = gate("/in", y, false)
			}
			d.Transitions = append(d.Transitions, e)
			d.Corridors = append(d.Corridors, Rect{Min: protocol.Vec2{X: -passageHalfWidth, Y: y - passageLength}, Max: protocol.Vec2{X: passageHalfWidth, Y: y}})
		}
		if role == RoleStart || role == RoleCombat {
			gate("/out", y+2*h, role == RoleCombat)
		}
		if r.Combat() {
			r.State = RoomIdle
			for j, kind := range group {
				offset := slots[j]
				if len(group) == 1 {
					offset = protocol.Vec2{Y: 3}
				}
				r.Spawns = append(r.Spawns, Spawn{Kind: kind, Position: center.Add(offset), Elite: role == RoleFinal})
			}
		}
		if role == RoleRest {
			d.Fountains = append(d.Fountains, Fountain{ID: fmt.Sprintf("fountain_%d", len(d.Fountains)+1), Position: center})
			d.Props = append(d.Props, Prop{Kind: Basin, Position: center, Radius: 1.28})
		}
		decor := stream(seed, attempt, i, "decor")
		for _, side := range []float32{-1, 1} {
			for _, end := range []float32{-1, 1} {
				pos := center.Add(protocol.Vec2{X: side * (w - 1), Y: end * (h - 2)})
				d.Props = append(d.Props, Prop{Kind: Brazier, Position: pos, Radius: .35, Yaw: decor.Float32() * 6})
			}
			if r.Combat() {
				pos := center.Add(protocol.Vec2{X: side * (w - 2), Y: float32(geometry.IntN(3) - 1)})
				p := Prop{Kind: m.obstacle, Position: pos, Radius: .42}
				if p.Kind == Sarcophagus {
					p.Radius = 0
					p.Half = protocol.Vec2{X: .74, Y: 1.28}
				}
				d.Props = append(d.Props, p)
			}
		}
		d.Rooms = append(d.Rooms, r)
	}
	add(sanctuary, RoleStart, nil)
	for i, groups := range encounters {
		m := catalog[stream(seed, attempt, i, "route").IntN(len(catalog))]
		group := groups[stream(seed, attempt, i, "encounter").IntN(len(groups))]
		add(m, RoleCombat, group)
		add(spring, RoleRest, nil)
	}
	add(finale, RoleFinal, lastGroup)
	planHorde(d, seed, attempt)
	traits := []protocol.Trait{protocol.BurningTrail, protocol.ThunderMark, protocol.Commander}
	choice := stream(seed, attempt, 6, "trait-v3").IntN(len(traits))
	setTrait(d, traits[choice])
	return Layout(*d)
}
