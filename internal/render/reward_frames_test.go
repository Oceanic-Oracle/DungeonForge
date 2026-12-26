package render

import (
	"fmt"
	"image/color"
	"os"
	"runtime"
	"testing"
	"time"

	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestRewardFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	rl.SetConfigFlags(rl.FlagWindowHidden | rl.FlagMsaa4xHint)
	rl.InitWindow(800, 540, "Reward reveals")
	defer rl.CloseWindow()
	defer CloseUI()
	defer LoadUIFont()()
	defer SetLanguage("en")
	r := New()
	defer r.Close()
	checkRewardBounds(t)
	checkSealedRewards(t)
	start := time.Unix(1, 0)
	var menu Menu
	for range 2 {
		for _, size := range [][2]int{{800, 540}, {1280, 720}} {
			width, height := size[0], size[1]
			rl.SetWindowSize(width, height)
			rl.PollInputEvents()
			for _, lang := range []string{"ru", "en"} {
				SetLanguage(lang)
				w := rewardWorld(t)
				run := uint64(start.Unix())
				r.InstallMap(run, dungeon.Standard())
				s := w.Snapshot()
				s.RunID = run
				r.UpdateCamera(s, 1, 1)
				camera := r.Camera()
				frame := func(ms int, phase string) {
					menu.BeginUIFrame(start.Add(time.Duration(ms)*time.Millisecond), true)
					capture := func() {
						if phase != "" {
							captureMenuSize(t, fmt.Sprintf("%s-%s-%s-%d", phase, r.Mode(), lang, width), width, height)
						}
					}
					if s.Curse.Open {
						r.DrawDealScene(s, 1, capture)
					} else {
						r.Draw(s, 1, s.Players[0].Position, nil, func() { finishUI(); capture() }, "")
					}
					if r.Camera() != camera {
						t.Fatal("reward moved camera")
					}
				}
				frame(0, "")
				frame(240, "seal")
				frame(440, "epic-fade")
				frame(650, "epic")
				frame(680, "fracture")
				frame(1100, "crack")
				frame(1280, "burst")
				frame(1430, "legendary-fade")
				frame(1500, "rays")
				frame(2050, "frame")
				menu.Settings.ReducedMotion = true
				frame(2100, "reduced")
				menu.Settings.ReducedMotion = false
				if err := w.ChooseUpgrade(1, p.Action{Choice: 3, Slot: p.SlotQ, OfferToken: 7}); err != nil {
					t.Fatal(err)
				}
				s = w.Snapshot()
				s.RunID = run
				frame(2150, "")
				frame(2400, "flight")
				frame(2700, "arrival")
				hero := &s.Players[0]
				hero.Deal = p.Deal{Token: 7, Upgrade: p.Upgrade{Ability: p.Dash, Rarity: "Epic"}}
				s.Curse = p.Curse{Room: hero.RoomID, Open: true, Position: hero.Position.Add(p.Vec2{Y: -1.75})}
				menu.BeginUIFrame(start.Add(3*time.Second), true)
				r.OpenDeal()
				frame(3000, "")
				frame(3400, "price")
				start = start.Add(4 * time.Second)
			}
		}
		r.ToggleMode("")
	}
}

// A hidden skill and a hidden upgrade of the same rarity must be
// indistinguishable, then show their own icons and descriptions.
func checkSealedRewards(t *testing.T) {
	t.Helper()
	h := rewardWorld(t).Snapshot().Players[0]
	card := currentRewardLayout().animatedCard(h.Offer.Token, false, 1)
	for i, rarity := range []string{"Epic", "Legendary"} {
		start, end := float32(epicFade), float32(epicSplit)
		if rarity == "Legendary" {
			start, end = legendFade, legendSplit
		}
		// Compare two different faces beneath identical effects. An abrupt
		// swap would produce either zero or full contrast at mid-fade.
		contrast := func(age float32) int {
			frames := [2][]color.RGBA{}
			for j, o := range []p.Reward{h.Offer.Choices[i+1], {Upgrade: p.Upgrade{Ability: p.Dash, Rarity: rarity}}} {
				rl.BeginDrawing()
				rl.ClearBackground(rl.Black)
				drawRewardCard(h, o, "2", card, false, rewardReveal{true, age})
				rl.DrawRenderBatchActive()
				im := captureFramebuffer()
				frames[j] = rl.LoadImageColors(im)
				rl.UnloadImage(im)
				rl.EndDrawing()
			}
			diff := 0
			for j, a := range frames[0] {
				b := frames[1][j]
				diff += int(max(a.R, b.R)-min(a.R, b.R)) + int(max(a.G, b.G)-min(a.G, b.G)) + int(max(a.B, b.B)-min(a.B, b.B))
			}
			return diff
		}
		hidden, half, full := contrast(start), contrast((start+end)/2), contrast(end)
		if hidden != 0 || full == 0 || half < full/5 || half > full*4/5 {
			t.Fatalf("%s reward contrast at start, midpoint and end: %d %d %d", rarity, hidden, half, full)
		}
	}
}

// Draw only the effects onto black. All effects must stay within the card.
func checkRewardBounds(t *testing.T) {
	t.Helper()
	layout := currentRewardLayout()
	for _, rarities := range [][3]string{{"Common", "Epic", "Legendary"}, {"Rare", "Rare", "Rare"}, {"Legendary", "Legendary", "Legendary"}} {
		for _, age := range []float32{.24, .47, epicReveal, .77, legendBreak, 1.3, legendSplit, 1.55, legendReveal} {
			rl.BeginDrawing()
			rl.ClearBackground(rl.Black)
			var cards [3]rewardCard
			for i, rarity := range rarities {
				x, y, w := layout.card(i)
				cards[i] = rewardCard{x: x, y: y, w: w, h: 268}
				reveal := rewardReveal{true, age}
				if rarity == "Epic" || rarity == "Legendary" {
					reveal.drawOverlay(cards[i], rarity)
				} else {
					reveal.drawEmblem(cards[i], y+54, rarity)
				}
			}
			rl.DrawRenderBatchActive()
			im := captureFramebuffer()
			pixels := rl.LoadImageColors(im)
			rl.UnloadImage(im)
			rl.EndDrawing()
			var changed [3]int
			for n, pixel := range pixels {
				if pixel.R == 0 && pixel.G == 0 && pixel.B == 0 {
					continue
				}
				x, y := int32(n%800), int32(n/800)
				inside := false
				for i, c := range cards {
					dx, dy := x-(c.x-c.w/2), y-c.y
					full := rarities[i] == "Legendary" && age < legendReveal || rarities[i] == "Epic" && age < epicReveal
					if dx >= 0 && dx < c.w && dy >= 0 && dy < c.h && (full || dy < 89 || dy > c.h-15 || dx < 14 || dx >= c.w-14) {
						changed[i]++
						inside = true
					}
				}
				if !inside {
					t.Fatalf("%v at %.2f outside safe area %d,%d %+v", rarities, age, x, y, pixel)
				}
			}
			for i, rarity := range rarities {
				if (age == .24 || rarity == "Legendary" && age >= .77) && changed[i] < 20 {
					t.Fatal("missing card effect", rarities, age, changed)
				}
				if age >= epicReveal && rarity != "Legendary" && changed[i] != 0 {
					t.Fatal("unfinished effect", rarity, age)
				}
			}
		}
	}
}
