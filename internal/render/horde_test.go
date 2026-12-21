package render

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func TestWaveLabel(t *testing.T) {
	old := russian
	defer func() { russian = old }()
	v := protocol.WaveState{Phase: protocol.WaveWarning, Number: 2, Total: 3, NextTick: 90}
	russian = true
	if got := waveLabel(v, 60); got != "Волна 2/3 — появление через 1.0 с" {
		t.Fatal(got)
	}
	russian = false
	v.Phase = protocol.WavePause
	if got := waveLabel(v, 91); got != "Wave 2/3 — break 0.0 s" {
		t.Fatal(got)
	}
}
