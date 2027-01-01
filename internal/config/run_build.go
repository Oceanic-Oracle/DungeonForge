package config

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	p "dungeonforge/internal/protocol"
)

// RunBuild is an optional historical receipt from the final authoritative
// local PlayerState. The fountain history deliberately excludes the initial
// draft: the server does not include that choice in RewardHistory. Final
// slots are shown separately, never used to guess the starting choice.
type RunBuild struct {
	Version        int              `json:"version"`
	Level          int              `json:"level"`
	Slots          [3]RunBuildSkill `json:"slots"`
	FountainCards  []RunBuildCard   `json:"fountain_cards,omitempty"`
	FinalModifiers []p.Upgrade      `json:"final_modifiers,omitempty"`
}

type RunBuildSkill struct {
	Skill  p.SkillID `json:"skill,omitempty"`
	Rarity string    `json:"rarity,omitempty"` // client catalog at recording
}

type RunBuildCard struct {
	Kind   string    `json:"kind"` // skill, modifier, stat
	Skill  p.SkillID `json:"skill,omitempty"`
	Rarity string    `json:"rarity,omitempty"`
	Stat   string    `json:"stat,omitempty"`
}

// Fixed-size arrays silently accept too few or too many JSON items in Go.
// A missing slot array is unknown, not proof that the hero had empty slots.
func (b *RunBuild) UnmarshalJSON(data []byte) error {
	type alias RunBuild
	var aux struct {
		alias
		Slots []RunBuildSkill `json:"slots"`
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	if len(aux.Slots) != 3 {
		return fmt.Errorf("invalid build slot count %d", len(aux.Slots))
	}
	*b = RunBuild(aux.alias)
	copy(b.Slots[:], aux.Slots)
	return nil
}

const runBuildVersion = 1
const maxBuildCards = 64 // public maze schema bounds fountains independently

func validHistoricalSkill(id p.SkillID) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for _, c := range string(id) {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_') {
			return false
		}
	}
	return true
}
func validHistoricalRarity(r string) bool { return slices.Contains(UpgradeRarities[:], r) }

// Known checks the serialized shape without consulting the current ability
// definitions. A skill removed in a future release is still a valid past
// receipt; the view can label it as no longer in the catalog.
func (b *RunBuild) Known() bool {
	if b == nil || b.Version != runBuildVersion || b.Level < 1 || b.Level > maxBuildCards+1 || len(b.FountainCards) != b.Level-1 || len(b.FinalModifiers) > 128 {
		return false
	}
	equipped := map[p.SkillID]bool{}
	for _, s := range b.Slots {
		if s.Skill == "" {
			if s.Rarity != "" {
				return false
			}
			continue
		}
		if !validHistoricalSkill(s.Skill) || s.Skill == p.BasicAttack || s.Skill == p.Dash || !validHistoricalRarity(s.Rarity) || equipped[s.Skill] {
			return false
		}
		equipped[s.Skill] = true
	}
	for _, c := range b.FountainCards {
		switch c.Kind {
		case "skill":
			if !validHistoricalSkill(c.Skill) || c.Skill == p.BasicAttack || c.Skill == p.Dash || !validHistoricalRarity(c.Rarity) || c.Stat != "" {
				return false
			}
		case "modifier":
			if !validHistoricalSkill(c.Skill) || !validHistoricalRarity(c.Rarity) || c.Stat != "" {
				return false
			}
		case "stat":
			if c.Skill != "" || c.Rarity != "" || (c.Stat != "health" && c.Stat != "resource") {
				return false
			}
		default:
			return false
		}
	}
	got := map[p.Upgrade]bool{}
	for _, u := range b.FinalModifiers {
		if !validHistoricalSkill(u.Ability) || !validHistoricalRarity(u.Rarity) || got[u] {
			return false
		}
		got[u] = true
	}
	return true
}

func runBuildFromSnapshot(run p.Welcome, s p.Snapshot) *RunBuild {
	hero, ok := journalHero(run, s)
	if !ok || s.Victory == s.Defeat || hero.Level < 1 || hero.Level > maxBuildCards+1 || len(hero.RewardHistory) != hero.Level-1 {
		return nil
	}
	definitions, ok := Classes[hero.Class]
	if !ok {
		return nil
	}
	skill := func(id p.SkillID) (RunBuildSkill, bool) {
		if id == "" {
			return RunBuildSkill{}, true
		}
		a, ok := definitions.Abilities[id]
		if !ok || !validHistoricalRarity(a.Rarity) {
			return RunBuildSkill{}, false
		}
		return RunBuildSkill{Skill: id, Rarity: a.Rarity}, true
	}
	b := &RunBuild{Version: runBuildVersion, Level: hero.Level}
	for i, slot := range []p.AbilitySlot{p.SlotQ, p.SlotE, p.SlotR} {
		entry, ok := skill(hero.Skills[slot])
		if !ok {
			return nil
		}
		b.Slots[i] = entry
	}
	for slot, id := range hero.Skills {
		if id != "" && slot != p.SlotQ && slot != p.SlotE && slot != p.SlotR {
			return nil
		}
	}
	validUpgrade := func(u p.Upgrade) bool {
		if !validHistoricalRarity(u.Rarity) {
			return false
		}
		if u.Ability == p.BasicAttack || u.Ability == p.Dash {
			return true
		}
		_, ok := definitions.Abilities[u.Ability]
		return ok
	}
	for _, r := range hero.RewardHistory {
		var c RunBuildCard
		switch {
		case r.Skill != "" && r.Stat == "" && r.Upgrade == (p.Upgrade{}):
			info, ok := skill(r.Skill)
			if !ok {
				return nil
			}
			c = RunBuildCard{Kind: "skill", Skill: info.Skill, Rarity: info.Rarity}
		case r.Skill == "" && r.Stat == "" && validUpgrade(r.Upgrade):
			c = RunBuildCard{Kind: "modifier", Skill: r.Upgrade.Ability, Rarity: r.Upgrade.Rarity}
		case r.Skill == "" && r.Upgrade == (p.Upgrade{}) && (r.Stat == "health" || r.Stat == "resource"):
			c = RunBuildCard{Kind: "stat", Stat: r.Stat}
		default:
			return nil // no guessed or partially recorded build
		}
		b.FountainCards = append(b.FountainCards, c)
	}
	for u, on := range hero.Upgrades {
		if !on {
			continue
		}
		if !validUpgrade(u) {
			return nil
		}
		b.FinalModifiers = append(b.FinalModifiers, u)
	}
	slices.SortFunc(b.FinalModifiers, func(a, c p.Upgrade) int {
		if cmp := strings.Compare(string(a.Ability), string(c.Ability)); cmp != 0 {
			return cmp
		}
		return slices.Index(UpgradeRarities[:], a.Rarity) - slices.Index(UpgradeRarities[:], c.Rarity)
	})
	if !b.Known() {
		return nil
	}
	return b
}
