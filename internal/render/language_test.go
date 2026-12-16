package render

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/render/view"
	"testing"
)

func TestRussianInterface(t *testing.T) {
	old := russian
	defer func() { russian = old }()
	russian = true
	for id, class := range config.Classes {
		if Text(class.Name) == class.Name {
			t.Error(class.Name)
		}
		for slot, a := range class.Abilities {
			desc := view.AbilityDescription(id, slot)
			if Text(a.Name) == a.Name || Text(desc) == desc {
				t.Error(a.Name)
			}
		}
	}
	if eventText("Тень joined as Ranger") != "Тень входит в группу (Следопыт)" {
		t.Error("join event")
	}
	if eventText("dash is on cooldown") != "Рывок ещё не готов" {
		t.Error("cooldown")
	}
	russian = false
	if Text("Language") != "Language" || eventText("Combat started: Склеп") != "Combat started: Crypt" {
		t.Error("English mode")
	}
}
