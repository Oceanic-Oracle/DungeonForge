package dungeon

// Public scenery only. A region never identifies a boss, reward or monster.
type Region uint8

const (
	Fortress Region = iota + 1
	Catacombs
	Cistern
	Chapel
)

// Distance through doors keeps adjacent halls in coherent bands, even on
// alternate routes. The two middle bands change order between expeditions.
func (l *Layout) assignRegions(seed int64) {
	depths := l.encounterDepths()
	first, second := Catacombs, Cistern
	if stream(seed, 0, 16, "maze/regions").IntN(2) == 0 {
		first, second = second, first
	}
	far := 0
	for _, n := range depths {
		far = max(far, n)
	}
	for i, r := range l.Rooms {
		n := depths[r.ID]
		switch {
		case i < 6 || n < 3:
			r.Region = Fortress
		case n < max(5, far/2):
			r.Region = first
		case n < max(7, 3*far/4):
			r.Region = second
		default:
			r.Region = Chapel
		}
	}
}
