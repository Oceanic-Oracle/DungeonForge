package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPassiveDescriptions(t *testing.T) {
	old := russian
	defer func() { russian = old }()
	seen := map[p.PassiveID]bool{}
	for _, class := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
		if len(config.Passives[class]) != 4 {
			t.Fatal(class)
		}
		for _, id := range config.Passives[class] {
			if seen[id] {
				t.Fatal(id)
			}
			seen[id] = true
			for _, ru := range []bool{false, true} {
				russian = ru
				prev := ""
				for level := 1; level <= 3; level++ {
					desc := passiveDescription(p.Passive{ID: id, Level: level})
					if passiveName(id) == "" || desc == prev || strings.Contains(desc, "%!") {
						t.Fatal(id, desc)
					}
					prev = desc
				}
			}
		}
	}
}
func TestAltarWindow(t *testing.T) {
	r := Renderer{runID: 1}
	s := p.Snapshot{RunID: 1}
	h := p.PlayerState{Awakening: &p.Awakening{Offer: p.AwakeningChoice{Room: "altar1"}}}
	r.OpenAltar(h)
	if !r.AltarOpen(s, h) {
		t.Fatal("closed")
	}
	r.altar.selected = 2
	h.Awakening.Offer.Revision++
	if r.AltarOpen(s, h) || r.altar.selected != 0 {
		t.Fatal("stale")
	}
	r.OpenAltar(h)
	h.Awakening = nil
	if r.AltarOpen(s, h) {
		t.Fatal("left altar")
	}
	h.Awakening = &p.Awakening{Offer: p.AwakeningChoice{Room: "altar1"}}
	r.OpenAltar(h)
	s.RunID++
	if r.AltarOpen(s, h) {
		t.Fatal("changed run")
	}
	s.RunID--
	r.OpenAltar(h)
	s.Rooms = []p.RoomState{{State: dungeon.RoomActive}}
	if r.AltarOpen(s, h) {
		t.Fatal("combat")
	}
}
func TestAltarFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires OpenGL")
	}
	dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS")
	if dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	g, err := dungeon.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	src, err := g.Layout.NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	d, err := src.Public().Install()
	if err != nil {
		t.Fatal(err)
	}
	type frame struct {
		name string
		s    p.Snapshot
	}
	var frames []frame
	for _, class := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
		w, err := simulation.NewWorldWithLayout(15, g.Layout)
		if err != nil {
			t.Fatal(err)
		}
		if err = w.AddPlayer(1, "Mira", class); err != nil {
			t.Fatal(err)
		}
		hero := w.Players[1]
		for n, id := range []p.RoomID{"altar1", "altar2", "altar3"} {
			room := w.Dungeon.Room(id)
			room.Visited = true
			hero.Position, hero.RoomID = room.Bounds.Center(), id
			s := w.Snapshot()
			s.RunID = 1
			a := s.Players[0].Awakening
			frames = append(frames, frame{[]string{"choice", "compare", "menu"}[n], s})
			c := a.Offer
			c.ID = a.Options[0].ID
			if err = w.ApplyAction(1, p.Action{Kind: p.ActionAwaken, Awakening: c, Sequence: uint32(n + 1)}); err != nil {
				t.Fatal(err)
			}
		}
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(1280, 720, "Altar")
	defer rl.CloseWindow()
	defer LoadUIFont()()
	defer SetLanguage("en")
	r := New()
	defer r.Close()
	r.InstallMap(1, d)
	r.Run.Mode = "maze"
	r.HideInteraction = true
	for _, size := range [][2]int{{800, 540}, {1280, 720}} {
		rl.SetWindowSize(size[0], size[1])
		for range 2 {
			for _, lang := range []string{"ru", "en"} {
				SetLanguage(lang)
				for _, f := range frames {
					stage, s := f.name, f.s
					h := &s.Players[0]
					r.cameraInitialized = false
					r.OpenAltar(*h)
					r.UpdateCamera(s, 1, 1)
					r.Draw(s, 1, h.Position, nil, func() {
						if stage == "menu" {
							m := Menu{inventory: true}
							m.Settings.FPS = 60
							m.Settings.Language = lang
							m.Settings.Renderer = string(r.Mode())
							m.Overlay(*h, nil)
						} else {
							r.DrawAltar(nil)
						}
						if dir == "" {
							return
						}
						rl.DrawRenderBatchActive()
						im := captureFramebuffer()
						defer rl.UnloadImage(im)
						path := filepath.Join(dir, fmt.Sprintf("%s-%d-%s-%s.png", string(h.Class)+"-"+stage, size[0], lang, r.Mode()))
						if im.Width != int32(size[0]) || im.Height != int32(size[1]) || !rl.ExportImage(*im, path) {
							t.Error(path)
						}
					}, "")
				}
			}
			r.ToggleMode("")
		}
	}
}
