package classes

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/protocol"
	"fmt"
)

func Definition(id protocol.ClassID) (config.Class, error) {
	c, ok := config.Classes[id]
	if !ok {
		return config.Class{}, fmt.Errorf("unknown class %q", id)
	}
	return c, nil
}

func Ability(class protocol.ClassID, slot protocol.AbilitySlot) (config.Ability, error) {
	c, err := Definition(class)
	if err != nil {
		return config.Ability{}, err
	}
	a, ok := c.Abilities[slot]
	if !ok {
		return config.Ability{}, fmt.Errorf("unknown ability %q", slot)
	}
	return a, nil
}
