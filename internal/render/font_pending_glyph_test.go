package render

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Real font and renderer regression. Actual mouse confirmation with
// deliberate test-only delayed send callback (no revision response).
func TestUIFontPendingGlyphFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	dir := os.Getenv("DUNGEONFORGE_SCREENSHOTS")

	type metric struct {
		Index, Value, Advance, OffsetX, OffsetY int32
		W, H                                    float32
		Ink                                     int
		Bitmap                                  string
		ImageW, ImageH                          int32
	}
	for _, size := range [][2]int{{800, 540}, {1280, 720}} {
		for _, lang := range []string{"ru", "en"} {
			t.Run(fmt.Sprintf("%dx%d/%s", size[0], size[1], lang), func(t *testing.T) {
				runtime.LockOSThread()
				defer runtime.UnlockOSThread()
				rl.SetConfigFlags(rl.FlagWindowHidden)
				bindTestWindow(rl.InitWindow, size[0], size[1])
				defer rl.CloseWindow()
				defer LoadUIFont()()
				defer CloseUI()
				defer SetLanguage("en")
				SetLanguage(lang)
				if uiFont.Texture.ID == 0 || int(rl.GetScreenWidth()) != size[0] || int(rl.GetScreenHeight()) != size[1] {
					t.Fatal("native UI font/window unavailable", rl.GetScreenWidth(), rl.GetScreenHeight())
				}
				want := []rune("→·±°Ёё—–«»…")
				for c := ' '; c <= '~'; c++ {
					want = append(want, c)
				}
				for c := 'А'; c <= 'я'; c++ {
					want = append(want, c)
				}
				metrics := map[string]metric{}
				for _, c := range want {
					g := rl.GetGlyphInfo(uiFont, c)
					a := rl.GetGlyphAtlasRec(uiFont, c)
					inkPx := 0
					hash := sha256.New()
					if g.Image.Data != nil && g.Image.Width > 0 && g.Image.Height > 0 {
						px := rl.LoadImageColors(&g.Image)
						for _, v := range px {
							hash.Write([]byte{v.R, v.G, v.B, v.A})
							if v.A != 0 {
								inkPx++
							}
						}
						rl.UnloadImageColors(px)
					}
					metrics[fmt.Sprintf("U+%04X", c)] = metric{rl.GetGlyphIndex(uiFont, c), g.Value, g.AdvanceX, g.OffsetX, g.OffsetY, a.Width, a.Height, inkPx, fmt.Sprintf("%x", hash.Sum(nil)), g.Image.Width, g.Image.Height}
				}
				t.Logf("atlas pixels %dx%d glyph count=%d, ellipsis=%+v question=%+v dot=%+v", uiFont.Texture.Width, uiFont.Texture.Height, uiFont.CharsCount, metrics["U+2026"], metrics["U+003F"], metrics["U+002E"])
				ellipsis, question := metrics["U+2026"], metrics["U+003F"]
				if ellipsis.Value != 0x2026 || ellipsis.Index == question.Index || ellipsis.Ink == 0 || ellipsis.Bitmap == question.Bitmap {
					t.Fatal("ellipsis is still missing or a question-mark fallback", ellipsis, question)
				}
				for _, c := range want {
					v := metrics[fmt.Sprintf("U+%04X", c)]
					if strings.ContainsRune("→·±°Ёё—–«»…", c) {
						t.Logf("U+%04X %q %+v", c, c, v)
					}
					if v.Value != int32(c) || v.W <= 0 || v.H <= 0 || c != ' ' && v.Ink == 0 {
						t.Fatal("previously requested symbol missing", c, v)
					}
				}
				if dir != "" {
					raw, err := json.MarshalIndent(metrics, "", "  ")
					if err != nil {
						t.Fatal(err)
					}
					if e := os.WriteFile(filepath.Join(dir, fmt.Sprintf("glyph-metrics-%s-%d.json", lang, size[0])), raw, 0600); e != nil {
						t.Fatal(e)
					}
				}

				px := func(text string) []color.RGBA {
					rl.BeginDrawing()
					rl.ClearBackground(ink)
					drawText(text, 15, 20, 20, gold)
					rl.DrawRenderBatchActive()
					im := captureFramebuffer()
					defer rl.UnloadImage(im)
					p := rl.LoadImageColors(im)
					r := append([]color.RGBA(nil), p...)
					rl.UnloadImageColors(p)
					rl.EndDrawing()
					return r
				}
				equal := reflect.DeepEqual(px(waitRelic()), px(strings.ReplaceAll(waitRelic(), "…", "?")))
				t.Logf("pending literal %q width=%d vs question width=%d, actual rendered fallback equality=%v", waitRelic(), textWidth(waitRelic(), 20), textWidth(strings.ReplaceAll(waitRelic(), "…", "?"), 20), equal)
				if equal {
					t.Fatal("rendered pending label still uses question fallback")
				}
				hero := p.PlayerState{Class: p.Guardian, Name: "GlyphProbe", Level: 1, Relics: &p.Relics{Revision: 9, Shards: 1}}
				hero.Relics.Best[p.Feather], hero.Relics.Best[p.Cloak] = 1, 1
				hero.Relics.Slots = [3]p.Relic{p.Feather, p.Cloak}
				m := Menu{Settings: config.DefaultClientSettings()}
				m.Settings.ReducedMotion = true
				m.OpenInventory(true)
				var sent []p.Action
				send := func(a p.Action) { sent = append(sent, a) }
				draw := func() { m.Overlay(hero, send) }
				click := func(x, y int32, fn func()) {
					t.Helper()
					rl.PlayAutomationEvent(rl.AutomationEvent{Type: 5})
					rl.PollInputEvents()
					rl.PlayAutomationEvent(rl.AutomationEvent{Type: 7, Params: [4]int32{x, y}})
					rl.PlayAutomationEvent(rl.AutomationEvent{Type: 6})
					if !rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
						t.Fatal("missing click edge")
					}
					rl.BeginDrawing()
					rl.ClearBackground(ink)
					fn()
					rl.EndDrawing()
				}
				shot := func(name string, fn func()) {
					rl.PlayAutomationEvent(rl.AutomationEvent{Type: 5})
					rl.PollInputEvents()
					rl.BeginDrawing()
					rl.ClearBackground(ink)
					fn()
					captureMenuSize(t, fmt.Sprintf("%s-%s-%d", name, lang, size[0]), size[0], size[1])
					rl.EndDrawing()
				}
				cx, cy := int32(size[0]/2), int32(size[1]/2)
				width := min(int32(960), int32(size[0])-40)
				x, y := cx-width/2, cy-192
				tab := (width - 32) / 3
				grid := width * 52 / 100
				step := (grid - 18) / 3
				slot2 := x + 12 + step + (step-6)/2
				slotY := y + 130
				rx, rw := x+grid, width-grid-12
				half := (rw - 34) / 2
				confirmX := rx + 12 + half/2
				click(x+16+tab+tab/2, y+24, draw)
				click(slot2, slotY, draw)
				click(confirmX, y+384, draw)
				click(confirmX, y+336, draw)
				if len(sent) != 1 || sent[0].Kind != p.ActionDismantleRelic || sent[0].RelicRevision != 9 || !m.relicPending {
					t.Fatal("actual pending action not reached", sent, m.relicPending)
				}
				shot("pending-relic", draw)
				// Same literal in the actual chest pending branch, using the normal
				// two-click destructive confirmation and a withheld response.
				hero.Relics.Nearby = p.RelicDrop{Room: "chest", Kind: p.Sundial, Rank: 1}
				hero.Relics.OfferToken = 77
				r := Renderer{}
				if !r.OpenChest(hero) {
					t.Fatal("fixture chest not opened")
				}
				chest := func() { r.DrawChest(hero, send) }
				click(cx, cy+185, chest)
				click(cx-190, cy+185, chest)
				if len(sent) != 2 || sent[1].Kind != p.ActionClaim || !r.chest.pending {
					t.Fatal("actual chest pending not reached", sent, r.chest.pending)
				}
				shot("pending-chest", chest)
			})
		}
	}
}
