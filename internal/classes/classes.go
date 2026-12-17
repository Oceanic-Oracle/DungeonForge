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

func Ability(class protocol.ClassID, skill protocol.SkillID) (config.Ability, error) {
	c, err := Definition(class)
	if err != nil {
		return config.Ability{}, err
	}
	a, ok := c.Abilities[skill]
	if !ok {
		return config.Ability{}, fmt.Errorf("unknown ability %q", skill)
	}
	return a, nil
}
