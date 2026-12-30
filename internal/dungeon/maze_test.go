package dungeon

import (
	"crypto/sha256"
	"dungeonforge/internal/protocol"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

func TestMaze(t *testing.T) {
	for _, seed := range []int64{0, -1, 42, 9079, 9753, 872589530} {
		g, err := GenerateMaze(seed)
		if err != nil {
			t.Fatal(err)
		}
		h, err := GenerateMaze(seed)
		if err != nil || !reflect.DeepEqual(g, h) {
			t.Fatal(seed, "nondeterministic")
		}
		if seed == 872589530 {
			t.Log(seed, g.Rejections)
			if g.Attempt != 1 || g.Fallback {
				t.Fatal("retry")
			}
		}
		l := mazeLayout(g.Seed, g.Attempt, 12345)
		if reflect.DeepEqual(g.Layout.Props, l.Props) {
			t.Fatal("no decor variation")
		}
		l.Props = g.Layout.Props
		if !reflect.DeepEqual(l, g.Layout) {
			t.Fatal("cosmetic stream leaked")
		}
		a, _ := l.NewDungeon()
		b, _ := l.NewDungeon()
		a.SetStartLocked(true)
		for _, r := range a.AllRooms() {
			if len(r.Waves) > 0 {
				r.Waves[0].Points[0].X++
			}
			if len(r.Spawns) > 0 {
				r.Spawns[0].Position.X++
			}
		}
		c, _ := l.NewDungeon()
		if b.StartExits()[0].Blocked() || !reflect.DeepEqual(b, c) || !reflect.DeepEqual(l, g.Layout) {
			t.Fatal("shared worlds")
		}
	}
}
func TestMazeFallback(t *testing.T) {
	g, err := generateMaze(99, func(int64, int, int64) Layout { return Layout{} })
	if err != nil || !g.Fallback || len(g.Rejections) != maxAttempts || !reflect.DeepEqual(g.Layout, mazeLayout(42, 0, 42)) {
		t.Fatal(err)
	}
	for _, breakMap := range []func(Layout){
		func(l Layout) { l.Corridors[0] = l.Corridors[1] },
		func(l Layout) { l.Fountains[1].Position = l.Fountains[0].Position },
		func(l Layout) {
			for _, r := range l.Rooms {
				if len(r.Waves) > 0 {
					r.Waves[0].Points[0] = r.Bounds.Min
				}
			}
		},
		func(l Layout) {
			for _, r := range l.Rooms {
				if len(r.Spawns) > 0 {
					r.Spawns[0].Position = r.Bounds.Min
				}
			}
		},
		func(l Layout) {
			for _, g := range l.Doors {
				g.Closed = true
			}
		},
	} {
		l := mazeLayout(42, 0, 42)
		breakMap(l)
		if _, err := CheckMaze(l); err == nil {
			t.Fatal("invalid maze accepted")
		}
	}
}
func TestMazeSpringGates(t *testing.T) {
	g, err := GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	d, err := g.Layout.NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range d.Public().Rooms {
		if r.Role == RoleFinal {
			t.Fatal("public final")
		}
	}
	// The pre-altar map must still reproduce all historical wire hashes.
	base := buildMazeBase(15, 0, 15, true)
	d, err = base.NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	historical := func() ([32]byte, error) {
		m := d.Public()
		m.Schema = 1
		data, err := json.Marshal(m)
		return sha256.Sum256(data), err
	}
	current, err := historical()
	if err != nil || fmt.Sprintf("%x", current) != "1fee0770b12cabda3c80094fd0bcef263c21bac69f31cf11e25e3501f8abd055" {
		t.Fatal("maze v3", err)
	}
	// Restore the old public role only to compare historical wire hashes.
	d.maze = false
	m := d.Public()
	hash, err := historical()
	if err != nil || len(m.Doors) != 2*len(m.Corridors) || fmt.Sprintf("%x", hash) != "e5dd6fb673a0961820a6115163dc3878cefc74cedd9485c7476398618f3f15fe" {
		t.Fatal("maze v2", err)
	}
	// Removing only spring gates must produce the exact v1 wire description.
	for i, e := range d.Transitions {
		if d.Room(e.From).Role == RoleRest {
			delete(d.Doors, e.Exit)
			d.Transitions[i].Exit = ""
		}
		if d.Room(e.To).Role == RoleRest {
			delete(d.Doors, e.Entry)
			d.Transitions[i].Entry = ""
		}
	}
	old, err := historical()
	if err != nil || fmt.Sprintf("%x", old) != "caa21bf38af27e068a8d8f304728875cc3c9d5eb530a4c62123209eaa4f50689" {
		t.Fatal("changed v1 layout", err)
	}
}

func TestMazeMaximum(t *testing.T) {
	for seed := int64(1); seed <= 300; seed++ {
		g, err := GenerateMaze(seed)
		if err != nil {
			t.Fatal(err)
		}
		if len(g.Layout.Rooms) != MaxMazeRooms || len(g.Layout.Corridors) < MaxMazeRooms {
			continue
		}
		d, err := g.Layout.NewDungeon()
		if err != nil {
			t.Fatal(err)
		}
		m := d.Public()
		raw, hash, err := m.Encode()
		if err != nil || sha256.Sum256(raw) != hash || len(raw) >= protocol.MaxFrameSize {
			t.Fatal(err)
		}
		client, err := DecodeMap(raw)
		if err != nil || !reflect.DeepEqual(m, client.Public()) {
			t.Fatal(err)
		}
		for _, r := range client.AllRooms() {
			if len(r.Waves)+len(r.Spawns) != 0 {
				t.Fatal("plan leak")
			}
		}
		t.Log(seed, len(raw), len(m.Corridors), len(m.Doors))
		for _, overflow := range []func(*PublicMap){
			func(p *PublicMap) { p.Rooms = make([]PublicRoom, 71) },
			func(p *PublicMap) { p.Corridors = make([]Rect, 141); p.Transitions = make([]Transition, 141) },
			func(p *PublicMap) { p.Doors = make([]PublicDoor, 281) },
			func(p *PublicMap) { p.Props = make([]Prop, 513) },
			func(p *PublicMap) { p.Fountains = make([]PublicFountain, 65) },
		} {
			bad := m
			overflow(&bad)
			if _, err := bad.Install(); err == nil || err.Error() != "invalid map schema or size" {
				t.Fatal("overflow", err)
			}
		}
		for range MaxTorches {
			m.Props = append(m.Props, Prop{Kind: Brazier, Position: d.Start, Radius: .35})
		}
		if _, err := m.Install(); err == nil {
			t.Fatal("torch overflow")
		}
		return
	}
	t.Fatal("no maximum maze")
}

func TestMazeBands(t *testing.T) {
	for band, groups := range map[DangerBand][][]protocol.EnemyKind{Low: mazeLight, Medium: mazeMedium, High: mazeHeavy} {
		for _, group := range groups {
			if len(group) > len(slots) {
				t.Fatal(group)
			}
			r := Room{Role: RoleCombat}
			for _, kind := range group {
				r.Spawns = append(r.Spawns, Spawn{Kind: kind})
			}
			z, err := r.InitialDanger()
			if err != nil || z.Band != band || z.Horde {
				t.Fatal(group, z, err)
			}
		}
	}
	g, err := GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range g.Layout.Rooms {
		if len(r.Waves) > 0 {
			z, err := r.InitialDanger()
			if err != nil || z.Score < 16 || !z.Horde || z.Band != High {
				t.Fatal(z, err)
			}
		}
	}
	r := g.Layout.Rooms[1]
	r.Spawns[1].Kind = C
	if _, err := CheckMaze(g.Layout); err == nil {
		t.Fatal("cleric replaced second warrior")
	}
}
