package view

import "dungeonforge/internal/protocol"

func AbilityDescription(class protocol.ClassID, slot protocol.AbilitySlot) string {
	switch class {
	case protocol.Guardian:
		switch slot {
		case protocol.SlotQ:
			return "Aegis: 60% less damage for you and nearby allies, 4s."
		case protocol.SlotE:
			return "War shout: stun within 5m and force enemies to attack you."
		case protocol.SlotR:
			return "Bastion: stronger group damage reduction, 6s."
		}
	case protocol.Ranger:
		switch slot {
		case protocol.SlotQ:
			return "Power shot: heavy piercing arrow. Costs 30 mana."
		case protocol.SlotE:
			return "Snare: place a hidden slowing trap under yourself. You can see your traps."
		case protocol.SlotR:
			return "Arrow fan: seven arrows in a wide cone."
		}
	case protocol.Cleric:
		switch slot {
		case protocol.SlotQ:
			return "Heal: restore 45 HP to the most injured nearby ally."
		case protocol.SlotE:
			return "Cleanse: remove slows, nets and stuns; +20% group damage, 4s."
		case protocol.SlotR:
			return "Sanctuary: group cleanse and protective shield."
		}
	}
	return ""
}
