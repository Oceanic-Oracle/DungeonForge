package classes

import (
	"dungeonforge/internal/protocol"
	"testing"
)

func TestAbilityValidation(t *testing.T) {
	if _, err := Ability(protocol.Guardian, protocol.Cleave); err != nil {
		t.Fatal(err)
	}
	if _, err := Ability(protocol.Guardian, "F"); err == nil {
		t.Fatal("accepted invalid slot")
	}
	if _, err := Definition("invalid"); err == nil {
		t.Fatal("accepted invalid class")
	}
}
