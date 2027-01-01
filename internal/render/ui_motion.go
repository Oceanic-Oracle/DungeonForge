package render

import (
	"image/color"
	"time"

	rl "github.com/gen2brain/raylib-go/raylib"
)

const (
	hoverIn      = 100 * time.Millisecond
	hoverOut     = 150 * time.Millisecond
	pressTime    = 70 * time.Millisecond
	windowIn     = 180 * time.Millisecond
	windowOut    = 120 * time.Millisecond
	tooltipDelay = 300 * time.Millisecond
)

// Retarget from the current value, including when a transition is reversed.
type transition struct {
	from, to float32
	start    time.Time
	duration time.Duration
}

func (t transition) at(now time.Time) float32 {
	if t.duration <= 0 {
		return t.to
	}
	u := min(float32(1), max(float32(0), float32(now.Sub(t.start))/float32(t.duration)))
	return t.from + (t.to-t.from)*u*u*(3-2*u)
}

func (t *transition) set(now time.Time, on bool, in, out time.Duration, instant bool) float32 {
	target, d := float32(0), out
	if on {
		target, d = 1, in
	}
	if instant {
		*t = transition{to: target}
	} else if t.to != target {
		*t = transition{t.at(now), target, now, d}
	}
	return t.at(now)
}

type controlMotion struct {
	hover, press, active transition
	seen                 uint64
}

type controlStyle struct{ hover, press, active float32 }

type uiMotion struct {
	audio              *gameAudio
	now                time.Time
	frame              uint64
	reduced, unfocused bool
	rearming           bool
	controls           map[string]controlMotion
	tooltip            string
	hintFrame          uint64
	since              time.Time
	window             string
	opacity            transition
	drawn              bool
	layer              rl.RenderTexture2D
	portraits          rl.Texture2D
}

// Like the font and raylib input, this state belongs to the single window
// on the drawing thread. Static captures without a frame clock are immediate.
var motion uiMotion

func (m *uiMotion) instant() bool { return m.reduced || m.unfocused || m.now.IsZero() }

func (m *uiMotion) reset() {
	clear(m.controls)
	m.tooltip = ""
	m.window = ""
	m.opacity = transition{}
	m.drawn = false
}

func (m *uiMotion) begin(now time.Time, reduced, focused bool) {
	lostFocus := !focused
	if m.unfocused != lostFocus || m.reduced != reduced {
		// A settings change or Alt+Tab must not reopen an existing window
		// from zero opacity. Drop old pointer state and any closing image.
		window, open := m.window, m.opacity.to == 1
		m.reset()
		if open {
			m.window = window
			m.opacity = transition{to: 1}
		}
	}
	m.now, m.reduced, m.unfocused = now, reduced, lostFocus
	for id, c := range m.controls {
		if c.seen != m.frame {
			delete(m.controls, id)
		}
	}
	if m.hintFrame != m.frame {
		m.tooltip = ""
	}
	m.frame++
	m.drawn = false
}

func (m *Menu) BeginUIFrame(now time.Time, focused bool) {
	motion.audio = m.audio
	motion.begin(now, m.Settings.ReducedMotion, focused)
	if !focused {
		m.drag = noSlider
		m.relicDrag = 0
		m.soundDrag = 0
		m.seed.focus = false
		m.seed.all = false
		m.ResetSkillSelection()
	}
}

// This passive hint is only used when our window is physically focused but
// the existing unfocused capture path still owns held controls.
func (m *Menu) ShowFocusRearm(waiting bool) { motion.rearming = waiting }

func CloseUI() {
	seal.close()
	if motion.portraits.ID != 0 {
		rl.UnloadTexture(motion.portraits)
	}
	if motion.layer.ID != 0 {
		rl.UnloadRenderTexture(motion.layer)
	}
	motion = uiMotion{}
}

func (m *uiMotion) control(id string, hot, down, active bool) controlStyle {
	if m.controls == nil {
		m.controls = make(map[string]controlMotion)
	}
	c, exists := m.controls[id]
	c.seen = m.frame
	hot = hot && !m.unfocused
	if hot && m.audio != nil {
		if down && c.press.to == 0 {
			m.audio.ui(clickCue, m.now)
		} else if exists && c.hover.to == 0 {
			m.audio.ui(hoverCue, m.now)
		}
	}
	style := controlStyle{
		c.hover.set(m.now, hot, hoverIn, hoverOut, m.instant()),
		c.press.set(m.now, hot && down, pressTime, pressTime, m.instant()),
		c.active.set(m.now, active, hoverIn, hoverOut, m.instant() || !exists),
	}
	m.controls[id] = c
	return style
}

func (m *uiMotion) hint(id string) bool {
	// The HUD also draws under the inventory. An idle layer cannot cancel
	// another layer's tooltip. begin expires a target after a missed frame.
	if m.unfocused || id == "" {
		return false
	}
	m.hintFrame = m.frame
	if m.tooltip != id {
		m.tooltip, m.since = id, m.now
	}
	return m.instant() || m.now.Sub(m.since) >= tooltipDelay
}

func uiMix(a, b color.RGBA, u float32) color.RGBA {
	lerp := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*u + .5) }
	return color.RGBA{lerp(a.R, b.R), lerp(a.G, b.G), lerp(a.B, b.B), lerp(a.A, b.A)}
}

func uiKeyPressed(key int32) bool {
	// Alt+Enter must not also select a menu entry or accept a reward.
	return !motion.unfocused && rl.IsKeyPressed(key) && (key != rl.KeyEnter || !altDown())
}

func buttonStyle(id string, hot, active bool) controlStyle {
	return motion.control(id, hot, hot && rl.IsMouseButtonDown(rl.MouseButtonLeft), active)
}

func (s controlStyle) gleam(x, y, w, h int32) {
	if s.hover > 0 {
		rl.DrawRectangleGradientV(x+1, y+1, w-2, h/2, rl.Fade(rl.White, .16*s.hover), rl.Blank)
	}
	if s.press > 0 {
		rl.DrawRectangle(x+1, y+1, w-2, h-2, rl.Fade(ink, .3*s.press))
	}
}

// Compute the displacement before hit testing. The same clock and ID are
// used in the input and drawing passes. Keep the lower edge fixed to avoid
// hover oscillation when the pointer rests on the bottom pixel.
func (m *uiMotion) lift(id string) int32 {
	if m.instant() {
		return 0
	}
	return int32(5*m.controls[id].hover.at(m.now) + .5)
}

func (m *uiMotion) windowAlpha(id string) float32 {
	if id != "" && id != m.window {
		// Keep the shared background steady when changing pages.
		if m.window != "" && m.opacity.to == 1 {
			m.opacity = transition{from: min(.82, m.opacity.at(m.now)), to: 1, start: m.now, duration: windowIn}
		} else {
			m.opacity = transition{}
		}
		m.window = id
	}
	a := m.opacity.set(m.now, id != "", windowIn, windowOut, m.instant())
	if id == "" && a == 0 {
		m.window = ""
	}
	return a
}

// Until the last modal has faded, clicks on its visible controls must not
// become attacks. Opening a new window by keyboard is always allowed.
func UIBlocksAttack() bool {
	return motion.unfocused || motion.window != "" && (motion.opacity.to == 1 || motion.opacity.at(motion.now) > 0)
}

func uiWindow(id string, draw func()) {
	m := &motion
	if m.now.IsZero() {
		draw()
		return
	}
	m.drawn = true
	if m.window != id {
		m.tooltip = ""
	}
	alpha := m.windowAlpha(id)
	if m.instant() {
		draw()
		return
	}
	m.drawLayer(alpha, draw)
}

// Reuse the UI texture only while it holds no closing window. HUD effects
// must never register a window or change input capture.
func hudFade(alpha float32, draw func()) {
	if alpha <= 0 {
		return
	}
	if alpha >= 1 || motion.window != "" {
		draw()
		return
	}
	motion.drawLayer(alpha, draw)
}

func (m *uiMotion) drawLayer(alpha float32, draw func()) {
	w, h := int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight())
	if w <= 0 || h <= 0 {
		return
	}
	if m.layer.Texture.Width != w || m.layer.Texture.Height != h {
		if m.layer.ID != 0 {
			rl.UnloadRenderTexture(m.layer)
		}
		m.layer = rl.LoadRenderTexture(w, h)
	}
	if m.layer.ID == 0 {
		draw()
		return
	}
	// Store premultiplied colour and coverage separately on transparent pixels.
	const (
		srcAlpha         = 0x0302
		oneMinusSrcAlpha = 0x0303
		add              = 0x8006
	)
	rl.BeginTextureMode(m.layer)
	rl.ClearBackground(rl.Blank)
	rl.SetBlendFactorsSeparate(srcAlpha, oneMinusSrcAlpha, 1, oneMinusSrcAlpha, add, add)
	rl.BeginBlendMode(rl.BlendCustomSeparate)
	draw()
	rl.EndBlendMode()
	rl.EndTextureMode()
	m.composite(alpha)
}

func (m *uiMotion) composite(alpha float32) {
	tex := m.layer.Texture
	if alpha <= 0 || tex.ID == 0 {
		return
	}
	a := uint8(255*alpha + .5)
	rl.BeginBlendMode(rl.BlendAlphaPremultiply)
	rl.DrawTexturePro(tex, rl.NewRectangle(0, 0, float32(tex.Width), -float32(tex.Height)), rl.NewRectangle(0, 0, float32(rl.GetScreenWidth()), float32(rl.GetScreenHeight())), rl.Vector2{}, 0, color.RGBA{a, a, a, a})
	rl.EndBlendMode()
}

func finishUI() {
	if !motion.drawn && motion.window != "" {
		motion.drawn = true
		motion.composite(motion.windowAlpha(""))
	}
}
