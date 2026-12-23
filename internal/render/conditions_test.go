package render

import (
	"testing"

	p "dungeonforge/internal/protocol"
)

func captureConditions(h *p.PlayerState, frame func(string, func())) {
	saved := *h
	defer func() { *h = saved }()
	h.Skills = map[p.AbilitySlot]p.SkillID{p.SlotQ: p.Aegis, p.SlotE: p.Cleave, p.SlotR: p.Avatar}
	h.Conditions = &p.Conditions{
		p.Fear: {End: 54}, p.Silence: {End: 142}, p.Weakness: {End: 219}, p.Infection: {End: 1331},
	}
	frame("fear", nil)
	frame("fear-tip", func() {
		drawConditionHint(badges(*h, 0)[0], int32(badgeRect(3).Y))
	})
	h.Conditions[p.Fear] = p.ConditionTimer{}
	h.ControlImmuneUntil = 3.9
	frame("silence", nil)
	h.ControlImmuneUntil = 0
	h.RootedUntil, h.StunnedUntil, h.SlowUntil = 2, .6, 3
	frame("debuffs", nil)
}

func TestConditionBadgesAndHotbar(t *testing.T) {
	defer SetLanguage("en")
	for _, lang := range []string{"ru", "en"} {
		SetLanguage(lang)
		h := p.PlayerState{Class: p.Guardian, Skills: map[p.AbilitySlot]p.SkillID{p.SlotQ: p.Aegis}, Conditions: &p.Conditions{p.Fear: {End: 30}, p.Silence: {End: 60}}}
		h.Resources.Mana = 100
		blocked := hotbarItems(h, 0)
		for i, item := range blocked[:3] {
			if item.blocked != altarText("Fear", "Страх") {
				t.Fatal(i, item.blocked)
			}
		}
		items := hotbarItems(h, 1)
		if items[0].blocked != "" || items[1].blocked != "" || items[2].blocked != altarText("Silenced", "Немота") {
			t.Fatal(items)
		}
		if b := badges(h, 1); len(b) != 1 || b[0].hint == "" || b[0].left != 1 || len(badges(h, 2)) != 0 {
			t.Fatal(b)
		}
		h.Conditions = nil
		h.StunnedUntil = 3
		if b := badges(h, 2); len(b) != 1 || b[0].kind != p.Stun {
			t.Fatal("old server", b)
		}
	}
}
