package dungeon

import "fmt"

// OpeningPaths follows both corridors from the start to the shared spring.
// The returned paths contain only fights, shorter path first.
func (d *Dungeon) OpeningPaths() (short, long []*Room, err error) {
	start := d.FindRoom(d.Start)
	exits := d.Neighbors(start)
	if len(exits) != 2 {
		return nil, nil, fmt.Errorf("expected two initial exits")
	}
	var paths [2][]*Room
	var spring *Room
	for i, e := range exits {
		prev, r := start, d.Room(e.To)
		for r != nil && r.Role == RoleCombat && len(paths[i]) < len(d.Rooms) {
			paths[i] = append(paths[i], r)
			next := d.Neighbors(r.ID)
			if len(next) != 2 {
				return nil, nil, fmt.Errorf("branch at %s", r.ID)
			}
			if next[0].To == prev {
				next = next[1:]
			}
			prev, r = r.ID, d.Room(next[0].To)
		}
		if r == nil || r.Role != RoleRest || (spring != nil && spring != r) {
			return nil, nil, fmt.Errorf("missing shared spring")
		}
		spring = r
	}
	short, long = paths[0], paths[1]
	if len(short) > len(long) {
		short, long = long, short
	}
	if len(short) != 1 || len(long) < 2 {
		return nil, nil, fmt.Errorf("unexpected opening lengths")
	}
	return short, long, nil
}
