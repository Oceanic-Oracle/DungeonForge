package simulation

import (
	"math/rand"
	"reflect"
	"slices"
	"testing"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func TestMazeStudyThresholds(t *testing.T) {
	m := studyMaze(15)
	w := layoutWorld(t, m.seed, m.layout)
	w.EnableCurse(true)
	for _, id := range m.walk("full").path[1:] {
		found := false
		r := w.Dungeon.Room(id)
		if r.Visited {
			continue
		}
		for _, hint := range w.Snapshot().Thresholds {
			if hint.Room == id {
				found = true
				hint.Room = ""
				if hint != m.hints[id] {
					t.Fatalf("hidden information at %s", id)
				}
			}
		}
		if !found {
			t.Fatal("threshold not visible", id)
		}
		r.Visited = true
	}
}

func TestMazeStudyRepeat(t *testing.T) {
	m := studyMaze(15)
	a := m.measure()
	if !reflect.DeepEqual(a, studyMaze(15).measure()) {
		t.Fatal("different audit for same seed")
	}
	for i, r := range a.routes {
		j := r.j
		if j.path[len(j.path)-1] != m.final || slices.Index(j.path, m.final) != len(j.path)-1 {
			t.Fatal("did not stop at boss")
		}
		for k, id := range j.path[1:] {
			if !slices.Contains(m.edges[j.path[k]], id) {
				t.Fatal("not adjacent", id)
			}
		}
		if i == 3 && (len(j.choices) != len(m.springs) || j.fights != len(m.edges)-len(m.springs)-5 || !slices.Contains(j.path, "altar1") || !slices.Contains(j.path, "altar2") || !slices.Contains(j.path, "altar3")) {
			t.Fatal("incomplete tour", j)
		}
	}
	// Moving the hidden stopping point changes only the suffix, even when
	// the replacement is a normal heavy room with identical visible signals.
	for _, mode := range []string{"blind", "care"} {
		orig := m.walk(mode)
		old := m.final
		for i, v := range orig.path {
			if v != old && m.hints[v] == m.hints[old] {
				m.final = v
				if !slices.Equal(m.walk(mode).path, orig.path[:i+1]) {
					t.Fatal("final leaked", mode)
				}
				break
			}
		}
		if m.final == old {
			t.Fatal("no decoy")
		}
		m.final = old
	}
}

func TestMazeStudyReturn(t *testing.T) {
	m := &mazeStudy{start: "s", final: "f", edges: map[roomID][]roomID{"s": {"a"}, "a": {"s", "b", "f"}, "b": {"a"}, "f": {"a"}}, springs: map[roomID]string{"a": "spring"}, hints: map[roomID]p.Threshold{"f": {Bones: 3}, "b": {Bones: 1}}}
	j := m.walk("care")
	if !slices.Equal(j.path, []roomID{"s", "a", "b", "a", "f"}) || len(j.choices) != 1 {
		t.Fatal(j)
	}
	for seed := int64(1); seed <= 10; seed++ {
		m.seed = seed
		j = m.walk("blind")
		if len(j.path) == 5 {
			break
		}
	}
	if len(j.path) != 5 || j.path[3] != "a" || len(j.choices) != 1 {
		t.Fatal(j)
	}
	opts := []doorOption{{to: "heavy", hint: p.Threshold{Bones: 3}}, {to: "light", depth: 3, hint: p.Threshold{Bones: 1}}}
	rng := rand.New(rand.NewSource(42))
	if pickDoor(opts, true, rng).to != "light" {
		t.Fatal("near light")
	}
	opts[1].depth = 5
	if pickDoor(opts, true, rng).to != "heavy" {
		t.Fatal("distant light")
	}
}

func TestMazeStudyRemaining(t *testing.T) {
	m := studyMaze(15)
	j := m.walk("full")
	x := m.build(j, p.Guardian, 0, false)
	if x.third < 3 {
		t.Fatal(x)
	}
	// Count first-time encounters directly in the suffix, ignoring returns.
	visited := map[roomID]bool{}
	choices, left := 0, 0
	for _, v := range j.path {
		if visited[v] || v == m.final {
			continue
		}
		visited[v] = true
		if m.springs[v] != "" {
			choices++
		} else if choices >= x.third && (*dungeon.Dungeon)(&m.layout).Room(v).Combat() {
			left++
		}
	}
	if left != x.left || left < 3 {
		t.Fatal(x, left)
	}
	j.fights = j.at[x.third-1]
	j.choices = j.choices[:x.third]
	if y := m.build(j, p.Guardian, 0, false); y.left != 0 || y.third != x.third {
		t.Fatal(y)
	}
}
