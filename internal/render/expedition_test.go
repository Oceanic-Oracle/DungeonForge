package render

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestExpeditionFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS")
	if dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	rl.SetConfigFlags(rl.FlagWindowHidden)
	rl.InitWindow(800, 540, "DungeonForge expedition")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer CloseUI()
	SetLanguage("ru")
	defer SetLanguage("en")
	m := Menu{Settings: config.DefaultClientSettings(), History: config.History{}}
	m.Settings.Language = "ru"
	m.Settings.ReducedMotion = true
	stats := &p.RunStats{Rooms: 23, Seconds: 1193}
	for i, cl := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
		a := p.SkillStats{Damage: 2345.3 + float32(i)*502.5, Healing: 379, Blocked: 36, Kills: 32, Casts: 156}
		h := p.HeroStats{Name: []string{"Подземный рыцарь", "Scout", "Ariadne"}[i], ID: p.EntityID(i + 1), Class: cl, SkillStats: a, Taken: 734, Deaths: i, Relics: 5, Skills: map[p.SkillID]p.SkillStats{p.BasicAttack: a, p.Dash: {Casts: 39}}}
		for k := range config.Classes[cl].Abilities {
			h.Skills[k] = p.SkillStats{Casts: 4}
		}
		stats.Heroes = append(stats.Heroes, h)
		m.History[uint64(i+1)] = config.RunRecord{Hero: h, Seed: 15, Seconds: 1193, Rooms: 23, Won: i != 2, Finished: 1798000000 + int64(i)}
	}
	capture := func(name string) int {
		rl.DrawRenderBatchActive()
		im := captureFramebuffer()
		defer rl.UnloadImage(im)
		if im.Width != 800 || im.Height != 540 || dir != "" && !rl.ExportImage(*im, filepath.Join(dir, name+".png")) {
			t.Fatal(name)
		}
		// Sample the scene between the header and the hotbar. Averaging over
		// the floor makes this insensitive to small changes in fire particles.
		pixels := rl.LoadImageColors(im)
		defer rl.UnloadImageColors(pixels)
		chroma := 0
		for y := 112; y < 424; y += 8 {
			for x := 0; x < 800; x += 8 {
				c := pixels[y*800+x]
				chroma += int(max(c.R, c.G, c.B) - min(c.R, c.G, c.B))
			}
		}
		return chroma
	}
	for _, name := range []string{"home", "statistics", "history"} {
		if name == "statistics" {
			m.pickHome(4)
		}
		m.historyOpen = name == "history"
		m.BeginUIFrame(time.Now(), true)
		rl.BeginDrawing()
		m.drawFront("")
		capture(name)
		rl.EndDrawing()
	}
	m.options = true
	for _, language := range []string{"en", "ru"} {
		SetLanguage(language)
		m.Settings.Language = language
		m.BeginUIFrame(time.Now(), true)
		rl.BeginDrawing()
		m.drawFront("")
		capture("settings-" + language)
		rl.EndDrawing()
	}
	m.options = false
	g, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	w, err := simulation.NewWorldWithLayout(15, g.Layout)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.AddPlayer(1, "Ariadne", p.Ranger); err != nil {
		t.Fatal(err)
	}
	d, err := w.Dungeon.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	r := New()
	defer r.Close()
	r.InstallMap(1, d)
	r.Run.Mode = "maze"
	r.Run.Seed = 15
	for range 2 {
		for region := dungeon.Fortress; region <= dungeon.Chapel; region++ {
			var hall *dungeon.Room
			for _, room := range w.Dungeon.Rooms {
				if room.Region == region && room.Role == dungeon.RoleCombat {
					hall = room
					break
				}
			}
			if hall == nil {
				t.Fatal(region)
			}
			hall.Visited = true
			c := hall.Bounds.Center()
			h := w.Players[1]
			h.Position, h.RoomID = c.Add(p.Vec2{Y: 3}), hall.ID
			s := w.Snapshot()
			s.Tick = 90
			r.geometry.dark = nil
			s.RunID = 1
			s.Enemies = []p.EnemyState{
				{ID: 106, Kind: p.Necromancer, RoomID: hall.ID, Position: c.Add(p.Vec2{X: -2}), Aim: h.Position, HP: 48, MaxHP: config.Monsters[p.Necromancer].MaxHP, State: p.LifeDrain, ImpactTick: 55 + config.DrainTicks, PhaseTick: 55, BoneShield: config.BoneShieldHP},
				{ID: 107, Kind: p.Mimic, RoomID: hall.ID, Position: c.Add(p.Vec2{X: 2}), Aim: h.Position, HP: config.Monsters[p.Mimic].MaxHP, MaxHP: config.Monsters[p.Mimic].MaxHP, State: p.MimicPull, ImpactTick: 99, PhaseTick: 78, SwarmPoint: h.Position}}
			r.cameraInitialized = false
			r.distance = 19
			r.UpdateCamera(s, 1, 1)
			var vivid, neutral int
			r.Draw(s, 1, c, nil, func() { vivid = capture(fmt.Sprintf("area-%d-%s", region, r.Mode())) }, "")
			stomp := s
			stomp.Enemies = nil
			stomp.Players = append([]p.PlayerState(nil), s.Players...)
			stomp.Players[0].Class = p.Guardian
			stomp.Players[0].Position = c
			stomp.Players[0].Name = "Ariadne"
			// Capture the normal wave and its droplets even when menu
			// fixtures above use reduced motion to skip UI transitions.
			reduced := motion.reduced
			motion.reduced = false
			r.UpdateCamera(stomp, 1, 1)
			r.Draw(stomp, 1, c, nil, func() { capture(fmt.Sprintf("floor-%d-%s", region, r.Mode())) }, "")
			stomp.Areas = []p.Area{{Owner: 1, CastTick: 84, Skill: p.Shout, Center: c, Direction: p.Vec2{Y: 1}, Radius: 6, Until: 3.35}}
			r.Draw(stomp, 1, c, nil, func() { capture(fmt.Sprintf("stomp-%d-%s", region, r.Mode())) }, "")
			motion.reduced = reduced
			r.UpdateCamera(s, 1, 1)
			if region == dungeon.Cistern {
				caster, chest := &s.Enemies[0], &s.Enemies[1]
				caster.Aim = c.Add(p.Vec2{X: -2.5, Y: 3})
				caster.SwarmPoint = caster.Aim
				for _, pair := range [][2]string{{p.SickleCast, p.MimicLeap}, {p.RaiseDead, p.MimicReel}, {p.CorpseBlast, p.MimicBite}} {
					caster.State, chest.State = pair[0], pair[1]
					r.geometry.dark = nil
					caster.PhaseTick, caster.ImpactTick = 78, 96
					chest.PhaseTick, chest.ImpactTick = 68, 96
					r.Draw(s, 1, c, nil, func() { capture(pair[0] + "-" + string(r.Mode())) }, "")
				}
				caster.State, chest.State = "move", "move"
				r.geometry.dark = nil
				caster.ImpactTick, chest.ImpactTick = 0, 0
				v := p.Vec2{X: -.68, Y: .73}.Normalize()
				s.Projectiles = []p.ProjectileState{{ID: 115, OwnerID: caster.ID, Kind: p.SoulSickle, Hostile: true,
					SpawnPosition: caster.Position, Position: caster.Position.Add(v.Mul(5)), Velocity: v.Mul(config.SickleSpeed), Radius: config.SickleRadius, Height: 1.03}}
				r.Draw(s, 1, c, nil, func() { capture("sickle-" + string(r.Mode())) }, "")
			}
			if region == dungeon.Chapel {
				hero := s.Players[0]
				hero.Relics = &p.Relics{Slots: [3]p.Relic{p.Fang, p.Sundial, p.Cloak}, Shards: 4}
				for k := p.Feather; k < p.RelicCount; k++ {
					hero.Relics.Best[k] = uint8(k%3 + 1)
					hero.Relics.History = append(hero.Relics.History, p.RelicDrop{Kind: k, Rank: hero.Relics.Best[k]})
				}
				hero.Relics.Best[p.HunterTip] = 2
				ui := Menu{inventory: true, showRelics: true, focusRelic: p.HunterTip, Settings: m.Settings}
				for _, page := range []string{"relics", "compare", "ledger", "hero"} {
					switch page {
					case "compare":
						ui.startSwap(hero.Relics)
						ui.pickRelic(hero.Relics, p.Sundial, 2)
					case "ledger":
						ui.CancelRelicSelection()
						ui.showRelics, ui.showLedger = false, true
					case "hero":
						ui.showLedger = false
					}
					ui.BeginUIFrame(time.Now(), true)
					r.Draw(s, 1, c, nil, func() { ui.Overlay(hero, func(p.Action) {}); capture(page + "-" + string(r.Mode())) }, "")
				}
				r.SetSaturation(100)
				r.Draw(s, 1, c, nil, func() { neutral = capture("neutral-" + string(r.Mode())) }, "")
				if neutral == 0 || vivid*100 < neutral*108 {
					t.Errorf("%s palette did not change enough, default %d vs neutral %d", r.Mode(), vivid, neutral)
				}
				r.SetSaturation(config.DefaultSaturation)
				s.Stats = stats
				s.Victory = true
				for i := range 2 {
					r.results.selected = i
					m.BeginUIFrame(time.Now(), true)
					r.Draw(s, 1, c, nil, func() { capture(fmt.Sprintf("result-%d-%s", i, r.Mode())) }, "")
				}
			}
		}
		pw, err := simulation.NewWorldWithLayout(15, g.Layout)
		if err != nil {
			t.Fatal(err)
		}
		if err = pw.AddPlayer(1, "Ariadne", p.Ranger); err != nil {
			t.Fatal(err)
		}
		q := pw.Dungeon.Room("m02")
		h := pw.Players[1]
		h.Position, h.RoomID = q.Bounds.Center().Add(p.Vec2{X: 2.6}), q.ID
		for range 46 {
			pw.Step(config.FixedDelta)
		}
		s := pw.Snapshot()
		s.RunID = 1
		if s.Players[0].Portal != 0 || s.ActivePortals != 0 {
			t.Fatal("portal opened early")
		}
		r.distance = 15
		r.UpdateCamera(s, 1, 1)
		r.Draw(s, 1, h.Position, nil, func() { capture("charge-" + string(r.Mode())) }, "")
		for range 50 {
			pw.Step(config.FixedDelta)
		}
		h.Position = pw.Dungeon.PortalPosition(q)
		s = pw.Snapshot()
		s.RunID = 1
		if s.Players[0].Portal != q.Portal || q.Portal == 0 {
			t.Fatal("portal unavailable")
		}
		s.ActivePortals = 14
		for i := range s.Rooms {
			s.Rooms[i].Visited = true
		}
		r.UpdateCamera(s, 1, 1)
		m.BeginUIFrame(time.Now(), true)
		r.Draw(s, 1, h.Position, nil, nil, "")
		m.BeginUIFrame(time.Now(), true)
		r.Draw(s, 1, h.Position, nil, func() { capture("portal-" + string(r.Mode())) }, "")
		r.OpenPortalMap(q.Portal)
		show := r.MapOverlay(s, 1)
		r.Draw(s, 1, h.Position, nil, func() { show(); capture("selection-" + string(r.Mode())) }, "")
		r.chart = chartCamera{}
		s.Players[0].PortalTick = s.Tick - 6
		r.Draw(s, 1, h.Position, nil, func() { capture("arrival-" + string(r.Mode())) }, "")
		r.transit = portalTransit{start: time.Now().Add(-135 * time.Millisecond), destination: 3, from: 1}
		r.Draw(s, 1, h.Position, nil, func() { r.drawTransit(s, s.Players[0]); capture("transit-" + string(r.Mode())) }, "")
		r.transit = portalTransit{}
		h = w.Players[1]
		for _, e := range w.Dungeon.Transitions {
			a, b := w.Dungeon.Room(e.From), w.Dungeon.Room(e.To)
			if a.Region == b.Region {
				continue
			}
			a.Visited, b.Visited = true, true
			h.Position, h.RoomID = w.Dungeon.Corridors[e.Corridor].Center(), ""
			s = w.Snapshot()
			s.RunID, s.Tick = 1, 90
			r.cameraInitialized = false
			r.UpdateCamera(s, 1, 1)
			r.Draw(s, 1, h.Position, nil, func() { capture("passage-" + string(r.Mode())) }, "")
			break
		}
		r.ToggleMode("")
	}
	gate := cryptKeyCampaign(t)
	r.InstallMap(2, gate.layout)
	gate.ready.RunID = 2
	r.UpdateCamera(gate.ready, 1, 1)
	m.BeginUIFrame(time.Now(), true)
	r.Draw(gate.ready, 1, gate.ready.Players[0].Position, nil, nil, "")
	m.BeginUIFrame(time.Now(), true)
	r.Draw(gate.ready, 1, gate.ready.Players[0].Position, nil, func() { capture("crypt-ready") }, "")
}
