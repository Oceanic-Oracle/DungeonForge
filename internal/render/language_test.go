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
	if Text("Entered server unavailable") != "Указанный сервер недоступен" {
		t.Error("manual address unavailable message")
	}
	if Text("Host ended the game") != "Хост завершил игру" {
		t.Error("host shutdown message")
	}
	russian = false
	if Text("Language") != "Language" || Text("Host ended the game") != "Host ended the game" || Text("Entered server unavailable") != "Entered server unavailable" || eventText("Combat started: Склеп") != "Combat started: Crypt" {
		t.Error("English mode")
	}
}
