package dungeon

import "slices"

// Layout holds initial values only. Worlds own all mutable copies.
type Layout Dungeon

var standard = Layout(*buildStandard())

func StandardLayout() Layout { return Layout(*Standard()) }

func Standard() *Dungeon {
	return standard.clone()
}

func (l Layout) clone() *Dungeon {
	d := &Dungeon{
		maze:        l.maze,
		training:    l.training,
		Start:       l.Start,
		Transitions: slices.Clone(l.Transitions),
		Props:       slices.Clone(l.Props),
		Corridors:   slices.Clone(l.Corridors),
		Fountains:   slices.Clone(l.Fountains),
		Rooms:       make([]*Room, len(l.Rooms)),
		Doors:       make(map[string]*Door, len(l.Doors)),
	}
	for i, r := range l.Rooms {
		if r == nil {
			continue
		}
		room := *r
		room.Spawns = slices.Clone(r.Spawns)
		room.partyPlan = slices.Clone(r.partyPlan)
		room.Waves = slices.Clone(r.Waves)
		for j, wave := range r.Waves {
			room.Waves[j].Kinds = slices.Clone(wave.Kinds)
			room.Waves[j].Points = slices.Clone(wave.Points)
		}
		room.DoorIDs = slices.Clone(r.DoorIDs)
		d.Rooms[i] = &room
	}
	for id, src := range l.Doors {
		if src == nil {
			d.Doors[id] = nil
			continue
		}
		door := *src
		d.Doors[id] = &door
	}
	return d
}

// NewDungeon checks caller-provided layouts before exposing a playable world.
func (l Layout) NewDungeon() (*Dungeon, error) {
	d := l.clone()
	if err := d.validateRoute(); err != nil {
		return nil, err
	}
	for _, r := range d.Rooms {
		if len(r.Waves) > 0 {
			if err := d.validateWaves(r); err != nil {
				return nil, err
			}
		}
	}
	return d, nil
}
