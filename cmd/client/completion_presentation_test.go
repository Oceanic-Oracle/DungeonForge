package main

import (
	p "dungeonforge/internal/protocol"
	"testing"
)

func TestCompletionPresentationCurrentConfirmedRunOnly(t *testing.T) {
	n := completionPresentation{17: "Could not save completion", 28: "Class completion saved (1/3)"}
	a := p.Welcome{RunID: 17}
	b := p.Welcome{RunID: 28}
	victory := p.Snapshot{RunID: 17, Victory: true}
	if n.current(a, victory) != n[17] {
		t.Fatal("original completion not shown")
	}
	// A delayed retry for another run does not replace the status of our own
	// victory, including a reconnect to that same authoritative run identity.
	n[28] = "Training unlocked"
	if n.current(a, victory) != n[17] || n.current(b, victory) != "" {
		t.Fatal("cross-run completion notice")
	}
	victory.RunID = 28
	if n.current(b, victory) != "Training unlocked" {
		t.Fatal("matching completion retry not shown")
	}
	for _, v := range []p.Snapshot{{RunID: 28}, {RunID: 28, Defeat: true}, {RunID: 28, Victory: true, Defeat: true}, {RunID: 28, Victory: true, Training: p.TrainingState{Epoch: 1}}, {RunID: 77, Victory: true}} {
		if n.current(b, v) != "" {
			t.Fatal("notice on incompatible snapshot", v.RunID, v.Victory, v.Defeat)
		}
	}
	if n.current(p.Welcome{}, p.Snapshot{Victory: true}) != "" {
		t.Fatal("unconfirmed run")
	}
}
