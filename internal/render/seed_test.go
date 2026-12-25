package render

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func TestSeedEditor(t *testing.T) {
	var e seedEditor
	for range 100 {
		old := e.value
		e.random()
		if n, err := parseSeed(e.value); err != "" || n == protocol.TrainingSeed {
			t.Fatal(e)
		}
		if old == e.value || len(e.value) < 8 || len(e.value) > 9 {
			t.Fatal(e)
		}
	}
	e.all = true
	e.insert("  15\n")
	e.erase()
	e.insert("5")
	if n, msg := parseSeed(e.value); n != 15 || msg != "" {
		t.Fatal(e)
	}
	for _, s := range []string{"", "0", "-0", "hi", "2.1", "1 2", "9223372036854775808", "-9223372036854775809"} {
		if _, msg := parseSeed(s); msg == "" {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"-9223372036854775808", "9223372036854775807", "-15"} {
		if _, msg := parseSeed(s); msg != "" {
			t.Fatal(s)
		}
	}
}

// A class selection, going back and selecting solo again must not roll
// another seed. Only Random (or an initially empty editor) chooses one.
func TestCampaignSeedThroughSoloMenu(t *testing.T) {
	m := Menu{}
	for _, class := range []protocol.ClassID{protocol.Ranger, protocol.Cleric, protocol.Guardian} {
		m.selectFront(soloScreen)
		if m.seed.value == "" {
			t.Fatal("no initial seed")
		}
		if class == protocol.Ranger {
			m.seed.all = true
			m.seed.insert("  -8281379412234\n")
		}
		m.Server = protocol.LobbySettings{Mode: "maze"}
		n, msg := parseSeed(m.effectiveSeedText())
		if msg != "" || n != -8281379412234 {
			t.Fatal("seed changed", class, n, msg)
		}
		m.requestRoom(1, n)
		if !m.Target.HasSeed || m.Target.Seed != n || m.Target.Limit != 1 {
			t.Fatal("not creating the displayed solo seed", m.Target)
		}
		m.Party = m.Target
		m.Party.ID = 1
		m.Selected = class
		if !m.CanCopySeed() || m.Party.Seed != n {
			t.Fatal("wrong class/pause copy seed")
		}
		m.LeftParty()
		m.Home()
	}
	m.Server = protocol.LobbySettings{Mode: "maze", Fixed: true, Seed: 42}
	if m.effectiveSeedText() != "42" {
		t.Fatal("fixed server must display/use its authoritative seed")
	}
}
