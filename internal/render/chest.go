package render

import (
	p "dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

type chestArt struct {
	base, lid       rl.Mesh
	room            p.RoomID
	token           uint64
	revision        uint32
	slot            int
	opened          float64
	pending         bool
	closing         p.RoomID
	closed          float64
	from            float32
	seen            map[p.RoomID]float64
	clock           func() float64
	impact, click   float64
	struck, clicked bool
}

func makeChest() chestArt {
	var box, lid sculpture
	const iron = 0x47454a
	const brass = 0xd29947
	const oak = 0x84401e
	box.box(0x331e18, v3(0, .35, 0), 1.52, .68, .89)
	for i := 0; i < 4; i++ {
		box.box(oak+uint32(i%3)*0x100b06, v3(0, .12+.162*float32(i), 0), 1.56, .151, .93)
	}
	// Local origin is the rear hinge axis.
	for i := 0; i < 6; i++ {
		z := .08 + .16*float32(i)
		h := .28 - .8*(z-.48)*(z-.48)
		lid.box(oak+uint32(i%3)*0x100c06, v3(0, h/2, z), 1.58, h, .157)
		for _, x := range []float32{-.58, .58} {
			lid.box(iron, v3(x, h/2, z), .14, h+.04, .16)
			lid.box(brass, v3(x, h+.027, z), .05, .021, .05)
		}
	}
	for _, k := range []float32{-1, 1} {
		box.box(iron, v3(0, .36+k*.286, 0), 1.62, .105, .99)
		box.box(iron, v3(k*.58, .35, 0), .14, .68, .99)
		box.rod(brass, v3(k*.58-.13, .7, -.48), v3(k*.58+.13, .7, -.48), .068, .068, 8)
		for _, y := range []float32{.18, .53} {
			box.box(brass, v3(k*.58, y, .5), .052, .052, .04)
		}
	}
	box.box(0x271815, v3(0, .691, 0), 1.34, .016, .72)

	return chestArt{base: box.upload(), lid: lid.upload()}
}
func (c *chestArt) close() { releaseSculpture(c.base); releaseSculpture(c.lid) }
func (r *Renderer) drawChests(s p.Snapshot, hero p.PlayerState) {
	c := &r.chest
	c.observe(s, hero, &r.rats)
	for _, ch := range s.Chests {
		if ch.Position.Distance(hero.Position) > 23 {
			continue
		}
		pos := worldPosition(ch.Position, 0)
		now := c.time()
		age, appearing := c.age(ch.Room, now)
		lift := float32(0)
		if appearing {
			lift = .62*(1-swingEase(age/.18)) + .05*float32(math.Sin(math.Pi*float64(swingEase((age-.18)/.12))))
			u := swingEase((age - .17) / .32)
			if u > 0 && u < 1 {
				for i := 0; i < 14; i++ {
					d := radial(float64(i) * 2.4)
					q := rl.Vector3Add(pos, v3(d.X*(.78+u*.48), .06+.18*u, d.Z*(.46+u*.5)))
					rl.DrawSphereEx(q, .13*(1-u), 3, 5, rl.Fade(rgb(0xc6ab88), .65*(1-u)))
				}
			}
		}
		open := c.progress(ch.Room, now)
		claimed := false
		if hero.Relics != nil {
			for _, item := range hero.Relics.History {
				if item.Room == ch.Room {
					open = 1
					claimed = true
					break
				}
			}
		}
		angle := 1.68 * swingEase((open-.16)/.68)
		draw := func(mesh rl.Mesh, m rl.Matrix) {
			if r.stylized != nil {
				r.stylized.drawSculpture(mesh, m, rl.White)
			} else {
				mat := r.geometry.material
				mat.GetMap(rl.MapDiffuse).Color = rl.White
				rl.DrawMesh(mesh, mat, m)
			}
		}
		if r.stylized != nil {
			r.stylized.contact(pos, 1.35, .93, 0, 240)
		} else {
			r.geometry.Draw(ShapeCube, pos, v3(1.75, .012, 1.1), 0, rgb(0x181414))
		}
		// Grow the whole assembly about its foot during the short descent.
		scale := float32(1)
		if appearing {
			scale = .12 + .88*swingEase(age/.14)
		}
		body := rl.MatrixMultiply(rl.MatrixScale(scale, scale, scale), rl.MatrixTranslate(pos.X, lift, pos.Z))
		draw(c.base, body)
		latch := rl.Vector3Transform(v3(0, .56-.23*swingEase(open/.2), .53), body)
		r.geometry.Draw(ShapeCube, latch, rl.Vector3Scale(v3(.28, .29, .085), scale), 0, rgb(0xe4ac4f))
		latch.Z += .055 * scale
		r.geometry.Draw(ShapeCube, latch, rl.Vector3Scale(v3(.067, .13, .025), scale), 0, ink)
		if open > 0 && !claimed && !c.pending {
			glow := rl.Vector3Add(pos, v3(0, lift+.705, 0))
			r.geometry.Draw(ShapeCube, glow, v3(1.31, .025, .68), 0, rl.Fade(rgb(0xff982f), .56*swingEase(open/.35)))
			if ch.Room == c.room && !c.pending {
				u := swingEase((open - .49) / .5)
				glow.Y += .95 * u
				rl.DrawSphereEx(glow, .29*u, 6, 9, rl.Fade(gold, .28))
				rl.DrawSphereEx(glow, .16*u, 4, 5, rgb(0xffedac))
			}
		}
		draw(c.lid, rl.MatrixMultiply(rl.MatrixMultiply(rl.MatrixRotateX(-angle), rl.MatrixTranslate(0, .7, -.48)), body))
	}
}
func (r *Renderer) OpenChest(hero p.PlayerState) bool {
	v := hero.Relics
	if hero.Dead || v == nil || v.Locked || v.OfferToken == 0 || r.chest.pending {
		return false
	}
	c := &r.chest
	now := c.time()
	start := now - float64(c.progress(v.Nearby.Room, now))*.52
	if born, ok := c.seen[v.Nearby.Room]; ok && born >= 0 {
		start = max(start, born+.18)
	}
	c.room, c.token, c.revision, c.slot, c.opened = v.Nearby.Room, v.OfferToken, v.Revision, -1, start
	c.clicked = false
	c.click = start + .055
	return true
}
func (r *Renderer) LidRaised() bool {
	return r.chest.room != "" && !r.chest.pending && r.chest.time()-r.chest.opened >= .52
}
func (r *Renderer) CloseChest() {
	c := &r.chest
	if c.room == "" {
		return
	}
	now := c.time()
	c.closing, c.closed, c.from = c.room, now, c.progress(c.room, now)
	c.room = ""
	c.pending = false
}
func (r *Renderer) AwaitingChest() bool { return r.chest.pending }
func (r *Renderer) RejectChest() {
	if r.chest.pending {
		r.CloseChest()
	}
}
func (r *Renderer) ChestOpen(s p.Snapshot, h p.PlayerState) bool {
	c, v := &r.chest, h.Relics
	if c.room == "" || s.RunID != r.runID || v == nil || v.Locked || h.Dead || h.StunnedUntil > frameTime(s) || s.Defeat || s.Victory || s.RewardOpen(h) || v.Nearby.Room != c.room || v.Revision != c.revision || v.OfferToken != c.token {
		r.CloseChest()
		return false
	}
	return true
}

func relicIcon(k p.Relic, x, y int32, scale float32) {
	at := func(a, b float32) rl.Vector2 { return rl.Vector2{X: float32(x) + a*scale, Y: float32(y) + b*scale} }
	line := func(a, b, c, d, w float32) { rl.DrawLineEx(at(a, b), at(c, d), scale*w, gold) }
	rl.DrawCircle(x, y, 22*scale, rgb(0x302b2a))
	rl.DrawCircleLines(x, y, 22*scale, uiBronze)
	switch k {
	case p.Feather:
		for i := float32(-8); i <= 8; i += 4 {
			line(i, -i, i-9, -i-1, 3)
			line(i, -i, i+2, -i+9, 3)
		}
		line(-13, 15, 12, -13, 2)
	case p.Cloak:
		for i := float32(-12); i <= 12; i += 3 {
			line(i*.35, -9, i, 12, 3)
		}
		rl.DrawCircle(x, y-int32(7*scale), 5*scale, rgb(0x754133))
	case p.Sundial:
		rl.DrawCircleLines(x, y, 15*scale, gold)
		for i := 0; i < 12; i++ {
			u := radial(float64(i) * math.Pi / 6)
			line(u.X*11, u.Z*11, u.X*14, u.Z*14, 2)
		}
		line(0, 0, 0, -10, 3)
		line(0, 0, 8, 3, 2)
	case p.StoneSeal:
		for _, s := range []float32{-1, 1} {
			line(0, -14, 12*s, -9, 3)
			line(12*s, -9, 9*s, 6, 3)
			line(9*s, 6, 0, 15, 3)
		}
		line(0, -8, 0, 8, 3)
	case p.AmberVessel:
		rl.DrawCircle(x, y+int32(4*scale), 10*scale, gold)
		line(-5, -12, 5, -12, 4)
		line(0, -11, 0, 0, 6)
	case p.WindSpurs:
		for i := float32(-8); i <= 8; i += 8 {
			line(-12, i+4, 10, i-4, 3)
		}
	case p.HunterTip:
		line(-11, 11, 11, -11, 3)
		line(11, -11, -5, -9, 4)
		line(11, -11, 9, 5, 4)
	case p.Fang:
		for i := float32(-8); i <= 8; i += 2 {
			line(i, -11, i*.5, 4, 2)
			line(i*.5, 4, -9, 15, 2)
		}
	}
}

func chestSlotAt(cx, y int32, mouse rl.Vector2) int {
	for i := 0; i < 3; i++ {
		x := float32(cx - 321 + int32(i)*216)
		dx, dy := mouse.X-x, mouse.Y-float32(y)
		if dx >= 0 && dx < 210 && dy >= 128 && dy < 277 || dx >= 86 && dx < 124 && dy >= 122 && dy < 128 {
			return i
		}
	}
	return -1
}

func (r *Renderer) DrawChest(h p.PlayerState, send func(p.Action)) {
	c, v := &r.chest, h.Relics
	if c.pending || v == nil || c.room == "" {
		return
	}
	drop := v.Nearby
	k := drop.Kind
	old := v.Best[k]
	w, height := int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight())
	boxH := int32(458)
	empty := v.Slots == [3]p.Relic{}
	if empty {
		boxH = 358
	}
	if old >= drop.Rank {
		boxH = 358
	} else if old > 0 {
		boxH = 424
	}
	cx, y := w/2, (height-boxH)/2
	choicePanel(cx-337, y, 674, boxH, uiBronze)
	relicIcon(k, cx-258, y+49, 1.4)
	rewardLine(relicName(k, drop.Rank), cx, y+21, 440, 24, gold)
	rewardLine(relicEffect(k, drop.Rank), cx, y+57, 455, 18, white)
	hint := Text("Select slot 1, 2 or 3")
	confirm := Text("Equip")
	if old == 0 && c.slot >= 0 {
		previous := Text("Empty")
		if item := v.Slots[c.slot]; item != 0 {
			previous = relicName(item, v.Best[item])
		}
		hint = fmt.Sprintf("%d   ·   %s  →  %s", c.slot+1, previous, relicName(k, drop.Rank))
	}
	if old > 0 {
		hint = Text("Collection complete") + "  ·  +0"
		confirm = Text("Confirm")
		if old < drop.Rank {
			hint = relicName(k, old) + "  →  " + relicName(k, drop.Rank)
			confirm = Text("Improve")
		} else if !v.Complete() {
			hint = fmt.Sprintf(Text("Shards after collection: %d"), v.Shards+1)
			confirm = Text("Take 1 shard")
		}
	}
	if old > 0 && v.Slots[0] != k && v.Slots[1] != k && v.Slots[2] != k {
		if old >= drop.Rank {
			hint = relicName(k, old) + "  ·  " + hint
		}
		hint = Text("In reserve") + "  ·  " + hint
	}
	rewardLine(hint, cx, y+96, 620, 18, gold)
	hovered := chestSlotAt(cx, y, rl.GetMousePosition())
	for i, item := range v.Slots {
		x := cx - 321 + int32(i)*216
		hot := old == 0 && hovered == i
		if old == 0 && (rl.IsKeyPressed(rl.KeyOne+int32(i)) || hot && rl.IsMouseButtonPressed(rl.MouseButtonLeft)) {
			c.slot = i
		}
		edge := uiBronze
		if hot || c.slot == i || item == k {
			edge = gold
		}
		panel(x, y+128, 210, 149, edge)
		choiceKey(x+105, y+136, fmt.Sprint(i+1), edge)
		relicIcon(item, x+105, y+176, .84)
		name := Text("Empty")
		if item != 0 {
			name = relicName(item, v.Best[item])
		}
		rewardLine(name, x+105, y+200, 202, 17, white)
		rewardLine(relicEffect(item, v.Best[item]), x+105, y+227, 204, 15, mist)
	}
	ready := old > 0 || c.slot >= 0
	current := k
	if old == 0 && ready {
		current = v.Slots[c.slot]
		if current != 0 {
			confirm = Text("Replace")
		}
	}
	if ready && current != 0 && old < drop.Rank {
		for i, item := range []p.Relic{current, k} {
			x := cx - 160 + int32(i)*320
			rank := v.Best[item]
			label := Text("Now")
			if i == 1 {
				rank = drop.Rank
				label = Text("After replacement")
			}
			rewardLine(label, x, y+290, 300, 17, gold)
			rewardLine(relicEffect(item, rank), x, y+317, 303, 16, white)
		}
		if old == 0 {
			rewardLine(Text("Removed item goes to reserve"), cx, y+350, 600, 16, mist)
		}
	}
	if old == 0 && ready && current == 0 && !empty {
		rewardLine(Text("Empty")+"  →  "+relicName(k, drop.Rank), cx, y+320, 600, 18, gold)
	} else if old == 0 && !ready && !empty {
		rewardLine(Text("Select a slot to compare"), cx, y+307, 600, 18, mist)
		rewardLine(Text("Removed item goes to reserve"), cx, y+345, 600, 16, mist)
	}
	by := y + boxH - 66
	if choiceButton(cx+5, by, 307, 44, "[Esc] "+Text("Leave in chest"), false, true) {
		r.CloseChest()
		return
	}
	if choiceButton(cx-312, by, 307, 44, "[Enter] "+confirm, true, ready) || ready && rl.IsKeyPressed(rl.KeyEnter) {
		c.pending = true
		send(p.Action{Kind: p.ActionClaim, Chest: c.room, OfferToken: c.token, RelicRevision: c.revision, Choice: c.slot})
	}
}

func (c *chestArt) time() float64 {
	if c.clock != nil {
		return c.clock()
	}
	return rl.GetTime()
}
func (c *chestArt) progress(room p.RoomID, now float64) float32 {
	if room == c.room {
		return min(1, max(0, float32((now-c.opened)/.52)))
	}
	if room == c.closing {
		return max(0, c.from-float32((now-c.closed)/.32))
	}
	return 0
}
func (c *chestArt) age(room p.RoomID, now float64) (float32, bool) {
	born, ok := c.seen[room]
	return float32(now - born), ok && born >= 0 && now-born < .5
}

// Seed the first snapshot silently, including on reconnect. Observe even
// distant rooms so a camera move cannot replay the landing.
func (c *chestArt) observe(s p.Snapshot, h p.PlayerState, voices *ratChorus) {
	now := c.time()
	first := c.seen == nil
	if first {
		c.seen = make(map[p.RoomID]float64)
		c.struck = true
	}
	for _, ch := range s.Chests {
		if _, ok := c.seen[ch.Room]; ok {
			continue
		}
		c.seen[ch.Room] = -1
		if first || ch.Position.Distance(h.Position) > 23 {
			continue
		}
		c.seen[ch.Room] = now
		c.impact = now + .18
		c.struck = false
		if c.room == ch.Room && c.opened < c.impact {
			c.opened = c.impact
			c.click = c.opened + .055
		}
	}
	play := func(v *ratVoice, at float64, played *bool, enabled bool) {
		if !enabled || now-at > .32 {
			v.stop()
			return
		}
		if now >= at {
			if !*played {
				v.stop()
				v.cursor = 0
				*played = true
			}
			v.update(1, .5)
		}
	}
	play(&voices[6], c.impact, &c.struck, c.impact > 0)
	play(&voices[4], c.click, &c.clicked, c.room != "")
}
