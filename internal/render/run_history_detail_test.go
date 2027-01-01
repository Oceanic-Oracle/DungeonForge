package render

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"strings"
	"testing"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func TestHistorySeedSignedAndSelection(t *testing.T) {
	for _, tc := range []struct {
		seed int64
		want string
	}{{15, "15"}, {-15, "-15"}, {math.MinInt64, "-9223372036854775808"}, {math.MaxInt64, "9223372036854775807"}} {
		if got := historySeedText(tc.seed); got != tc.want {
			t.Fatal(got, tc.want)
		}
		table := historyTableSeed(tc.seed)
		if len(tc.want) > 13 && (!strings.Contains(table, "...") || table == tc.want) {
			t.Fatal("long table seed not compact", table)
		}
	}
	if historySeedAvailable(0) || historySeedAvailable(p.TrainingSeed) || !historySeedAvailable(math.MinInt64) {
		t.Fatal("wrong valid seed")
	}
	rows := []config.RunRecord{{RunID: 105}, {RunID: 101}}
	if historySelection(rows, 101) != 101 || historySelection(rows, 42) != 105 || historySelection(nil, 101) != 0 {
		t.Fatal("selection escaped visible rows")
	}
	if len(historyMapLabel(nil)) == 0 || strings.Contains(historyMapLabel(nil), "19") {
		t.Fatal("legacy layout invented")
	}
	layout := &config.RunMapSignature{Generator: 19, Schema: 2, PublicSHA256: strings.Repeat("d", 64), Attempt: 4, Fallback: true}
	label := historyMapLabel(layout)
	if !strings.Contains(label, "19") || !strings.Contains(label, "dddddddddddd") || strings.Contains(label, layout.PublicSHA256) {
		t.Fatal(label)
	}
}

func runHistoryUIFixture(t *testing.T) config.History {
	t.Helper()
	profile := t.TempDir()
	h := config.History{}
	for i, seed := range []int64{math.MinInt64, math.MaxInt64, 15, 501, -91, 3, 945} {
		r := config.RunRecord{RunID: uint64(i + 1), Finished: int64(10000000 - i*5000), Seed: seed, Won: i%2 == 0, Hero: p.HeroStats{Class: p.Ranger, SkillStats: p.SkillStats{Damage: float32(325 + i)}}, Rooms: 5 + i, Seconds: 500 + i*40}
		if i%3 == 0 {
			r.Layout = &config.RunMapSignature{Generator: 19, Schema: 2, PublicSHA256: strings.Repeat("a7", 32), Attempt: 1, Fallback: i == 0}
		}
		if err := h.Save(profile, r); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := config.LoadHistory(profile)
	if err != nil || len(loaded) != len(h) {
		t.Fatal(loaded, err)
	}
	return loaded
}

func TestRunHistoryProvenanceFrames(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	h := runHistoryUIFixture(t)
	defer SetLanguage("ru")
	for _, size := range [][2]int{{800, 540}, {1280, 720}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			rl.SetConfigFlags(rl.FlagWindowHidden)
			bindTestWindow(rl.InitWindow, size[0], size[1])
			defer rl.CloseWindow()
			defer LoadUIFont()()
			defer CloseUI()
			for _, lang := range []string{"ru", "en"} {
				SetLanguage(lang)
				m := Menu{Settings: config.DefaultClientSettings(), History: h, historyOpen: true}
				for _, fixture := range []struct {
					name  string
					id    uint64
					page  int
					class p.ClassID
					want  uint64
				}{{"known", 1, 0, "", 1}, {"legacy", 2, 0, "", 2}, {"last", 1, 1, "", 6}, {"other-class", 1, 0, p.Cleric, 0}} {
					m.historySelected, m.runPage, m.statsClass = fixture.id, fixture.page, fixture.class
					rl.BeginDrawing()
					rl.ClearBackground(rgb(0x171f30))
					m.statistics(int32(size[0]/2), int32(size[1]/2))
					captureMenuSize(t, fmt.Sprintf("atlas-history-%s-%s-%d", fixture.name, lang, size[0]), size[0], size[1])
					rl.EndDrawing()
					if m.historySelected != fixture.want {
						t.Fatal(fixture, m.historySelected)
					}
				}
			}
		})
	}
}
