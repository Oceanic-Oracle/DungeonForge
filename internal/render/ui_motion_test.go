package render

import (
	"testing"
	"time"

	p "dungeonforge/internal/protocol"
)

func TestUIClock(t *testing.T) {
	start := time.Unix(1, 0)
	for _, fps := range []int{30, 60, 144, 240} {
		var m uiMotion
		step := func(ms int) (controlStyle, float32) {
			m.begin(start.Add(time.Duration(ms)*time.Millisecond), false, true)
			id := "home"
			if ms >= 180 {
				id = ""
			}
			return m.control("play", ms < 180, ms < 180, false), m.windowAlpha(id)
		}
		next := 0
		for _, at := range []int{0, 35, 50, 70, 90, 100, 180, 240, 255, 300, 330} {
			for next*1000/fps < at {
				step(next * 1000 / fps)
				next++
			}
			s, a := step(at)
			check := func(got, want float32) {
				if got != want {
					t.Fatalf("%d fps, %d ms: got %g, want %g", fps, at, got, want)
				}
			}
			switch at {
			case 35:
				check(s.press, .5)
			case 50:
				check(s.hover, .5)
			case 70:
				check(s.press, 1)
			case 90:
				check(a, .5)
			case 100:
				check(s.hover, 1)
			case 180:
				check(a, 1)
			case 240:
				check(a, .5)
			case 255:
				check(s.hover, .5)
			case 300:
				check(a, 0)
			case 330:
				check(s.hover, 0)
			}
		}
	}
}

func TestUIReopenFocusAndEpoch(t *testing.T) {
	defer CloseUI()
	start := time.Unix(1, 0)
	m := Menu{drag: saturationSlider, skillSelection: slotSelection{pressed: p.SlotQ}}
	m.BeginUIFrame(start, true)
	motion.windowAlpha("inventory")
	if !UIBlocksAttack() {
		t.Fatal("uncaptured opening")
	}
	m.BeginUIFrame(start.Add(90*time.Millisecond), true)
	if motion.windowAlpha("") != .5 || !UIBlocksAttack() {
		t.Fatal("close interrupted opening")
	}
	m.BeginUIFrame(start.Add(150*time.Millisecond), true)
	if motion.windowAlpha("inventory") != .25 {
		t.Fatal("jump on reopen")
	}
	motion.control("slot", true, true, false)
	motion.hint("slot")
	m.BeginUIFrame(start.Add(time.Second), false)
	if m.drag != noSlider || m.skillSelection.pressed != "" || motion.hint("slot") || len(motion.controls) != 0 || !UIBlocksAttack() {
		t.Fatal("focus loss")
	}
	m.BeginUIFrame(start.Add(2*time.Second), true)
	r := Renderer{}
	r.OpenDeal()
	if !UIBlocksAttack() || motion.windowAlpha("deal") != 0 {
		t.Fatal("deal delay")
	}
	m.BeginUIFrame(start.Add(2190*time.Millisecond), true)
	if motion.windowAlpha("deal") != .5 {
		t.Fatal("deal mid fade")
	}
	r.ResetRunWindows()
	if UIBlocksAttack() || motion.window != "" || motion.opacity != (transition{}) {
		t.Fatal("old epoch")
	}
	m.Settings.ReducedMotion = true
	m.BeginUIFrame(start.Add(3*time.Second), true)
	r.OpenDeal()
	if motion.windowAlpha("deal") != 1 || !motion.hint("a") || motion.control("a", true, true, true) != (controlStyle{1, 1, 1}) || motion.lift("a") != 0 {
		t.Fatal("instant open")
	}
	if motion.windowAlpha("") != 0 || UIBlocksAttack() {
		t.Fatal("instant close")
	}
}

func TestUIStableIDsAndHitArea(t *testing.T) {
	defer CloseUI()
	defer SetLanguage("en")
	start := time.Unix(1, 0)
	motion.begin(start, false, true)
	l := rewardLayout{400, 270, 768}
	first := l.animatedCard(9, false, 0)
	motion.control(first.id, true, false, false)
	motion.control("history", false, false, true)
	if motion.hint("skill") {
		t.Fatal("early hint")
	}
	SetLanguage("ru")
	motion.begin(start.Add(100*time.Millisecond), false, true)
	card := l.animatedCard(9, false, 0)
	if first.id != card.id || first.y-card.y != 5 || card.y+card.h != first.y+first.h || l.animatedCard(10, false, 0).y != first.y || l.animatedCard(9, true, 0).y != first.y {
		t.Fatal(first, card)
	}
	x, y := float32(card.x), float32(card.y)
	if !card.contains(x, y-14) || card.contains(x, y-15) || !card.contains(x+25, y) || card.contains(x+25, y-1) || card.contains(x, y+float32(card.h)) {
		t.Fatal("card bounds")
	}
	motion.control("history", false, false, false)
	if motion.hint("skill") {
		t.Fatal("early hint")
	}
	motion.begin(start.Add(175*time.Millisecond), false, true)
	if motion.control("history", false, false, false).active != .5 || motion.hint("skill") {
		t.Fatal("tab transition")
	}
	motion.begin(start.Add(300*time.Millisecond), false, true)
	if motion.hint("") || !motion.hint("skill") || motion.hint("other") {
		t.Fatal("hint delay or target")
	}
	motion.begin(start.Add(350*time.Millisecond), false, true)
	motion.hint("")
	motion.begin(start.Add(time.Second), false, true)
	if motion.hint("other") {
		t.Fatal("leaving a row must reset the hint delay")
	}
}
