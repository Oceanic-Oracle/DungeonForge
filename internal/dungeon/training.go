package dungeon

import (
	p "dungeonforge/internal/protocol"
	"fmt"
)

// TrainingLayout is a tree. Every encounter is a leaf off a safe gallery.
func TrainingLayout(seed int64) Layout {
	l := Layout{training: true, Doors: map[string]*Door{}}
	add := func(parent *Room, id p.RoomID, name string, x, y, h float32, role RoomRole, kinds ...p.EnemyKind) *Room {
		c := p.Vec2{X: x, Y: y}
		half := p.Vec2{X: h, Y: h}
		r := &Room{ID: id, Name: name, Bounds: Rect{Min: c.Sub(half), Max: c.Add(half)}, Role: role, State: RoomCleared, Visited: role == RoleStart}
		if r.Combat() {
			r.State = RoomIdle
		}
		for i, k := range kinds {
			offset := []p.Vec2{{}, {X: 3}, {X: -3}, {Y: 3}, {Y: -3}}[i]
			r.Spawns = append(r.Spawns, Spawn{Kind: k, Position: c.Add(offset)})
		}
		l.Rooms = append(l.Rooms, r)
		if parent != nil {
			l.link(parent, r)
		}
		for _, dx := range []float32{1 - h, h - 1} {
			l.Props = append(l.Props, Prop{Kind: Brazier, Radius: .35, Position: c.Add(p.Vec2{X: dx, Y: h - 1})})
		}
		return r
	}
	hub := add(nil, "hub", "Центр", 0, 0, 8, RoleStart)
	add(hub, "king", "Моргрейв", -25, 0, 12, RoleCombat, p.Morgrave)
	north := hub
	for i := 1; i <= 2; i++ {
		id := p.RoomID(fmt.Sprintf("spring%d", i))
		north = add(north, id, "Фонтан", 0, -18*float32(i), 7, RoleRest)
		if i == 1 {
			// A second independent boss leaf, not a detour through Morgrave.
			// Players may also jump here directly from the hub's training panel.
			add(north, "lich", "Лич", -54, -18, 14, RoleFinal, p.Lich)
		}
		pos := north.Bounds.Center()
		l.Fountains = append(l.Fountains, Fountain{ID: string(id), Position: pos})
		l.Props = append(l.Props, Prop{Kind: Basin, Position: pos, Radius: 1.28})
	}
	add(north, "altar", "Алтарь пробуждения", -18, -36, 7, RoleAltar)
	yard := add(north, "yard", "Мишени и союзники", 0, -57, 10, RoleRest)
	w, a, c := p.SkeletonWarrior, p.SkeletonArcher, p.SkeletonCleric
	east, south := hub, hub
	for i := 0; i < 3; i++ {
		d := float32(37 + i*21)
		ex := d - 15
		east = add(east, p.RoomID(fmt.Sprintf("east%d", i)), "Враги", ex, 0, 5, RoleRest)
		south = add(south, p.RoomID(fmt.Sprintf("south%d", i)), "Особые", 0, d, 5, RoleRest)
		for j := 0; j < 2; j++ {
			side := float32(17 * (2*j - 1))
			switch 2*i + j {
			case 0:
				add(east, "warrior", "Скелет-воин", ex, side, 9, RoleCombat, w)
				planWaves(add(south, "horde", "Орда", side, d, 9, RoleCombat), seed, 0, "training")
			case 1:
				add(east, "archer", "Скелет-лучник", ex, side, 9, RoleCombat, a)
				heavy := add(south, "chest", "Сундук · 5 скелетов", side, d, 9, RoleCombat, w, a, c, w, a)
				heavy.Spawns[0].Elite = true
			case 2:
				add(east, "cleric", "Скелет-клирик", ex, side, 9, RoleCombat, c)
				add(south, "curse", "Сделка · воин и стрелок", side, d, 9, RoleCombat, w, a)
			case 3:
				add(east, "rat", "Костяная крыса", ex, side, 9, RoleCombat, p.BoneRat)
				r := add(south, "trail", "Воин · огненный след", side, d, 9, RoleCombat, w)
				r.Spawns[0].Elite = true
				r.Spawns[0].Trait = p.BurningTrail
			case 4:
				add(east, "skull", "Взрывающийся череп", ex, side, 9, RoleCombat, p.ExplodingSkull)
				r := add(south, "thunder", "Лучник · гром", side, d, 9, RoleCombat, a)
				r.Spawns[0].Elite = true
				r.Spawns[0].Trait = p.ThunderMark
			case 5:
				add(east, "ghoul", "Гуль и две крысы", ex, side, 9, RoleCombat, p.Ghoul, p.BoneRat, p.BoneRat)
				r := add(south, "command", "Командир · два воина", side, d, 9, RoleCombat, c, w, w)
				r.Spawns[0].Elite = true
				r.Spawns[0].Trait = p.Commander
			}
		}
	}
	east = add(east, "east3", "Враги", 83, 0, 5, RoleRest)
	add(east, "spears", "Два копейщика", 83, -17, 9, RoleCombat, p.Spearman, p.Spearman)
	add(east, "necromancer", "Некромант и три воина", 83, 17, 9, RoleCombat, p.Necromancer, w, w, w)
	add(east, "spirits", "Два блуждающих духа", 103, 0, 9, RoleCombat, p.Spirit, p.Spirit)
	add(south, "heal", "Клирик и раненый", 0, 99, 9, RoleCombat, c, w)
	add(north, "mimic", "Мимик", 19, -36, 8, RoleRest).Mimic = true
	// Append new rooms: previously recorded encounters and map numbers stay stable.
	gallery1 := add(yard, "v20gallery1", "Северная галерея I", 0, -83, 5, RoleRest)
	gallery2 := add(gallery1, "v20gallery2", "Северная галерея II", 0, -105, 5, RoleRest)
	gallery3 := add(gallery2, "v20gallery3", "Северная галерея III", 0, -128, 5, RoleRest)
	watch := add(gallery1, "shieldbearer", "Щитоносец и лучник", -20, -83, 9, RoleCombat, p.Shieldbearer, a)
	center := watch.Bounds.Center()
	watch.Spawns[0].Position = center.Add(p.Vec2{X: 1.6})
	watch.Spawns[1].Position = center.Add(p.Vec2{X: -2.4})
	add(gallery1, "spider", "Пещерный паук", 20, -83, 9, RoleCombat, p.CaveSpider)
	add(gallery2, "possessed_knight", "Одержимый рыцарь", -20, -105, 9, RoleCombat, p.PossessedKnight)
	styleGargoyleCourt(&l, add(gallery2, "gargoyle", "Горгулья", 20, -105, 9, RoleCombat, p.Gargoyle))
	add(gallery3, "bone_golem", "Костяной голем", 0, -150, 11, RoleCombat, p.BoneGolem)
	l.styleBossArenas()
	return l
}
