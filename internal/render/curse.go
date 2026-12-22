package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"math"
)

func NearCurse(s protocol.Snapshot, p protocol.PlayerState) bool {
	return (p.Relics == nil || p.Relics.OfferToken == 0) && s.Curse.Open && !p.Dead && !s.Defeat && !s.Victory && p.RoomID == s.Curse.Room && p.Position.Distance(s.Curse.Position) <= config.InteractionRange
}

// A remote party member may start combat or move the group while the panel is open.
func DealOpen(s protocol.Snapshot, p protocol.PlayerState, token uint64) bool {
	return token != 0 && token == p.Deal.Token && NearCurse(s, p) && !s.RewardOpen(p)
}

func (r *Renderer) drawCurse(s protocol.Snapshot, id protocol.EntityID) {
	if s.Curse.Open {
		drawBasin(s.Curse.Position, float64(s.Tick)/protocol.TickRate+float64(s.FrameOffset), r.stylized == nil, false)
	}
	for _, p := range s.Players {
		if p.Rune.Due <= s.Tick {
			continue
		}
		pos := p.Rune.Position
		tint := rl.Violet
		if p.ID == id {
			tint = rl.Red
		}
		ring(pos, .14, protocol.RuneRadius, tint)
		ring(pos, .14, protocol.RuneRadius-.045, tint)
		for i := 0; i < 6; i++ {
			dir := radial(float64(i) * math.Pi / 3)
			v := protocol.Vec2{X: dir.X, Y: dir.Z}
			tip := worldPosition(pos.Add(v.Mul(1.4)), .16)
			for _, sign := range []float32{-1, 1} {
				base := pos.Add(v.Mul(1.06)).Add(v.Perp().Mul(.18 * sign))
				rl.DrawCylinderEx(tip, worldPosition(base, .16), .018, .018, 5, tint)
			}
		}
		ring(pos, .15, protocol.RuneRadius*float32(p.Rune.Due-s.Tick)/protocol.RuneDelay, tint)
		rl.DrawCylinderEx(worldPosition(pos, .18), worldPosition(p.Position, 1), .024, .024, 6, tint)
	}
}

func (r *Renderer) curseHUD(s protocol.Snapshot, p protocol.PlayerState) {
	for _, owner := range s.Players {
		if owner.Rune.Due <= s.Tick {
			continue
		}
		v := rl.GetWorldToScreen(worldPosition(owner.Rune.Position, .35), r.camera)
		label := fmt.Sprintf("%s  %.1f", owner.Name, float32(owner.Rune.Due-s.Tick)/protocol.TickRate)
		centerText(label, int32(v.X), int32(v.Y)+14, 17, white)
	}
	c := s.Curse
	if c.Room == "" || p.Dead {
		return
	}
	msg := ""
	if NearCurse(s, p) && (p.Deal.Accepted || p.Deal.Chains) {
		msg = Text("Deal accepted")
	} else if NearCurse(s, p) && p.Deal.Declined {
		msg = Text("Deal declined")
	} else if NearCurse(s, p) && p.Deal.Token == 0 {
		msg = Text("No eligible epic upgrades")
		if p.Resources.MaxHP <= protocol.CurseCost {
			msg = Text("Requires more than 20 max HP")
		}
	} else if c.WithRune && !c.Open {
		if room := r.dungeon.Room(c.Room); room != nil && p.Position.Y >= room.Bounds.Min.Y-8 && p.Position.Y <= room.Bounds.Min.Y+3 && p.Rune.Due == 0 {
			msg = Text("First hit marks you once. Leave the rune within 1.5 s or take 6 damage.")
		}
	}
	if msg != "" {
		w := int32(rl.GetScreenWidth())
		rl.DrawRectangle(0, 123, w, 28, ink)
		rewardLine(msg, w/2, 126, w-24, 18, rl.Violet)
	}
}

func dealLayout() (int32, int32, int32) {
	w := min(int32(484), int32(rl.GetScreenWidth()/2)+12)
	return int32(rl.GetScreenWidth()) - w - 12, (int32(rl.GetScreenHeight()) - 512) / 2, w
}
func dealButton(i int) (int32, int32, int32, int32) {
	x, y, w := dealLayout()
	switch i {
	case 0:
		return x + 16, y + 237, w - 32, 36
	case 2:
		return x + 16, y + 384, w - 32, 36
	case 1:
		return x + 16, y + 458, (w - 40) * 3 / 5, 38
	default:
		return x + 24 + (w-40)*3/5, y + 458, w - 40 - (w-40)*3/5, 38
	}
}
func DealInput(d protocol.Deal) int {
	for i, key := range []int32{rl.KeyOne, rl.KeyTwo, rl.KeyThree, rl.KeyEscape} {
		if i == 0 && d.Upgrade.Ability == "" {
			continue
		}
		if rl.IsKeyPressed(key) || rl.IsMouseButtonPressed(rl.MouseButtonLeft) && over(dealButton(i)) {
			return i + 1
		}
	}
	return 0
}

func chainsInfo(cx, y, width int32) {
	relicIcon(chainsIcon, cx-138, y+10, .65)
	rewardLine(Text("Martyr's Chains"), cx, y, width, 21, rgb(0xd0a6e2))
	rewardLine(Text("Combat: -15% damage taken, -10% walk speed"), cx, y+26, width, 17, white)
	rewardLine(Text("Dash unchanged. No HP cost."), cx, y+48, width, 16, mist)
	rewardLine(Text("Cannot be removed until the run ends."), cx, y+69, width, 16, gold)
}

func DrawDeal(p protocol.PlayerState) {
	if p.Deal.Token == 0 {
		return
	}
	x, y, w := dealLayout()
	cx := x + w/2
	accent := rgb(0xd0a6e2)
	choicePanel(x, y, w, 512, accent)
	available := p.Deal.Upgrade.Ability != ""
	if available {
		title, desc, _, _ := rewardInfo(p, protocol.Reward{Upgrade: p.Deal.Upgrade}, false)
		id := p.Deal.Upgrade.Ability
		icon := skillIcon[id]
		if id == protocol.BasicAttack {
			icon = 5
		} else if id == protocol.Dash {
			icon = 3
		}
		spellIcon(x+40, y+35, p.Class, icon, accent)
		rewardLine(title, cx-18, y+21, w-170, 24, gold)
		rewardLine(Text("Epic"), x+w-54, y+25, 88, 17, accent)
		rl.DrawRectangle(x+18, y+61, w-36, 1, rgb(0x745767))
		fitDescription(desc, cx, y+73, w-42, 22, 63)
		rl.DrawRectangle(x+12, y+139, w-24, 94, rgb(0x17141c))
		rewardLine(Text("Cost for this run"), cx-78, y+147, w-194, 18, white)
		rewardLine(Text("-20 max HP"), x+w-94, y+145, 152, 21, rgb(0xffad98))
		hp, limit := p.Resources.AfterDeal()
		for i, label := range []string{"Before", "After"} {
			v, m := p.Resources.HP, p.Resources.MaxHP
			if i == 1 {
				v, m = hp, limit
			}
			yy := y + 180 + int32(i)*26
			rewardLine(Text(label), x+51, yy-3, 65, 16, white)
			width := func(n float32) int32 { return int32(float32(w-226) * n / max(1, p.Resources.MaxHP)) }
			rl.DrawRectangle(x+92, yy, width(m), 13, rgb(0x52414a))
			rl.DrawRectangle(x+92, yy, width(v), 13, rgb(0xd96062))
			for j := width(m) + 4; j < width(p.Resources.MaxHP); j += 5 {
				rl.DrawLine(x+92+j, yy, x+88+j, yy+12, rgb(0xad8981))
			}
			rewardLine(fmt.Sprintf("%.0f / %.0f", v, m), x+w-73, yy-4, 106, 17, white)
		}
	} else {
		rewardLine(Text("Epic"), cx, y+60, w-40, 24, gold)
		reason := "No eligible epic upgrades"
		if p.Resources.MaxHP <= protocol.CurseCost {
			reason = "Requires more than 20 max HP"
		}
		rewardLine(Text(reason), cx, y+114, w-36, 19, mist)
	}
	chainsInfo(cx, y+287, w-36)
	rewardLine(Text("Expires when the next fight starts."), cx, y+430, w-30, 16, accent)
	for i, label := range []string{"[1] " + Text("Take epic upgrade"), "[2] " + Text("Decline forever"), "[3] " + Text("Take the chains"), "[Esc] " + Text("Leave deal")} {
		a, b, c, d := dealButton(i)
		choiceButton(a, b, c, d, label, i == 0 && available || i == 2, i != 0 || available)
	}
}

// Keep the bowl in the open half of the frame without changing gameplay aim.
func (r *Renderer) DrawDealScene(s protocol.Snapshot, id protocol.EntityID, after func()) {
	hero, ok := LocalPlayer(s, id)
	if !ok || !DealOpen(s, hero, hero.Deal.Token) {
		return
	}
	previous := r.camera
	r.dealVisible = true
	defer func() { r.camera = previous; r.dealVisible = false }()
	offset := rl.Vector3Subtract(previous.Position, previous.Target)
	right := rl.Vector3Normalize(v3(offset.Z, 0, -offset.X))
	_, _, width := dealLayout()
	distance := float32(9)
	shift := distance * float32(math.Tan(float64(previous.Fovy)*math.Pi/360)) * float32(width) / float32(rl.GetScreenHeight())
	r.camera.Target = rl.Vector3Add(worldPosition(s.Curse.Position, .55), rl.Vector3Scale(right, shift))
	r.camera.Position = rl.Vector3Add(r.camera.Target, rl.Vector3Scale(rl.Vector3Normalize(offset), distance))
	r.Draw(s, id, hero.Position, nil, func() {
		DrawDeal(hero)
		if after != nil {
			after()
		}
	}, "")
}
