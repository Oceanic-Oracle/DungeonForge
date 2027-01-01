package render

import (
	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	"fmt"
	rl "github.com/gen2brain/raylib-go/raylib"
	"os"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"
)

type activeTextVariant struct {
	class    p.ClassID
	skill    p.SkillID
	modifier string
	hero     p.PlayerState
	a        config.Ability
}

func activeTextVariants() []activeTextVariant {
	var vs []activeTextVariant
	for _, class := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
		for _, skill := range config.UpgradeableSkills[class] {
			for _, variant := range []string{"base", "Common", "Rare", "Epic", "Legendary", "all"} {
				u := p.Upgrades{}
				if variant == "all" {
					for _, rarity := range config.UpgradeRarities {
						u[p.Upgrade{Ability: skill, Rarity: rarity}] = true
					}
				} else if variant != "base" {
					u[p.Upgrade{Ability: skill, Rarity: variant}] = true
				}
				h := p.PlayerState{Class: class, Upgrades: u, Skills: map[p.AbilitySlot]p.SkillID{p.SlotQ: skill}}
				vs = append(vs, activeTextVariant{class, skill, variant, h, config.SkillStats(skill, config.Classes[class].Abilities[skill], u)})
			}
		}
	}
	return vs
}

// Actual render text only: never round or change the authoritative Ability.
func TestActiveSkillTextPrecisionAndConditions(t *testing.T) {
	old := russian
	defer func() { russian = old }()
	vs := activeTextVariants()
	if len(vs) != 180 {
		t.Fatalf("want 30 base+120 single+30 all, got %d", len(vs))
	}
	noise := regexp.MustCompile(`\d+\.\d{5,}|%!`)
	for _, ru := range []bool{false, true} {
		russian = ru
		for _, v := range vs {
			all := append([]string{skillEffect(v.skill, v.a), skillCardEffect(v.skill, v.a), skillDetails(v.a)}, skillTooltip(v.hero, v.skill, v.a)...)
			for _, text := range all {
				if text == "" || noise.MatchString(text) {
					t.Errorf("%s %s ru=%v malformed text %q", v.skill, v.modifier, ru, text)
				}
			}
			if len(skillTooltip(v.hero, v.skill, v.a)) != 2+len(v.hero.Upgrades) {
				t.Fatalf("%s missing modifier tooltip", v.skill)
			}
		}
		for _, check := range []struct {
			id          p.SkillID
			mod, en, ru string
			upgrade     bool
		}{
			{p.Cleave, "Common", "54 damage", "Урон 54", false},
			{p.PowerShot, "Common", "60 damage", "Урон 60", false},
			{p.HareTurn, "Rare", "3.6 m", "3.6 м", false},
			{p.QuarryBell, "Rare", "3.6 m", "3.6 м", false},
			{p.PilgrimOil, "Rare", "2.8 m", "2.8 м", false},
			{p.PilgrimOil, "base", "ignites once", "разово 32 урона", false},
			{p.PilgrimOil, "Legendary", "First contact", "Первое касание героя", true},
			{p.Aegis, "base", "at cast", "при применении", false},
			{p.IronStep, "Legendary", "extra slash", "Дополнительный взмах", true},
			{p.LastBastion, "base", "blocks up to 20", "блок до 20", false},
			{p.FletchingWind, "base", "ends after 3", "поймав 3", false},
			{p.RoyalFalcon, "Epic", "including you", "включая вас", true},
			{p.RoyalFalcon, "Epic", "once", "один раз", true},
			{p.Sanctuary, "Legendary", "heroes inside gain 15", "герои внутри получают 15", true},
			{p.SunNeedle, "base", "First hit 28", "первый удар 28", false},
			{p.CenserSweep, "base", "soul sickles", "серпов некроманта", false},
			{p.CenserSweep, "Legendary", "within 5 m of the shot", "в пределах 5 м от снаряда", true},
			{p.JudgmentBell, "Legendary", "50% of base damage", "50% базового урона", true},
			{p.SeraphDescent, "Legendary", "wounded by a wing", "раненные крылом", true},
		} {
			var got string
			for _, v := range vs {
				if v.skill == check.id && v.modifier == check.mod {
					got = skillEffect(v.skill, v.a)
					if check.upgrade {
						_, got, _, _ = rewardInfo(v.hero, p.Reward{Upgrade: p.Upgrade{Ability: v.skill, Rarity: check.mod}}, false)
					}
					break
				}
			}
			want := check.en
			if ru {
				want = check.ru
			}
			if !strings.Contains(got, want) {
				t.Errorf("%s/%s ru=%v must include %q: %q", check.id, check.mod, ru, want, got)
			}
		}
	}
}

func TestActiveSkillTextNativeFits(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_RENDER_TEST") != "1" {
		t.Skip("requires GL")
	}
	for _, dims := range [][2]int{{800, 540}, {1440, 900}} {
		t.Run(fmt.Sprintf("%dx%d", dims[0], dims[1]), func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			rl.SetConfigFlags(rl.FlagWindowHidden)
			bindTestWindow(rl.InitWindow, dims[0], dims[1])
			defer rl.CloseWindow()
			defer LoadUIFont()()
			defer CloseUI()
			defer SetLanguage("en")
			if uiFont.Texture.ID == 0 {
				t.Fatal("native text font unavailable")
			}
			l := currentRewardLayout()
			_, _, cardWidth := l.card(0)
			vs := activeTextVariants()
			for _, lang := range []string{"ru", "en"} {
				SetLanguage(lang)
				if russian != (lang == "ru") {
					t.Fatal("language not enabled", lang)
				}
				count, overflow := 0, 0
				minFont := int32(18)
				longest := activeTextVariant{}
				longestDesc := ""
				check := func(v activeTextVariant, label, s string, width, preferred, height int32) {
					count++
					lines, n := fittedLines(s, width, preferred, height)
					minFont = min(minFont, n)
					bad := s == "" || int32(len(lines))*(n+3) > height || strings.Join(lines, " ") != strings.Join(strings.Fields(s), " ")
					for _, line := range lines {
						if textWidth(line, n) > width {
							bad = true
						}
					}
					if bad {
						overflow++
						t.Logf("OVERFLOW %s %s/%s %s %s size=%d area=%dx%d lines=%d %q", lang, v.class, v.skill, v.modifier, label, n, width, height, len(lines), s)
					}
				}
				for _, v := range vs {
					check(v, "catalog", skillEffect(v.skill, v.a), 685, 18, 57)
					text := skillCardEffect(v.skill, v.a)
					height := int32(100)
					if rewardComparison(v.hero, p.Reward{Skill: v.skill}, false) != "" {
						height = 73
					}
					check(v, "skill reward card", text, cardWidth-32, 18, height)
					check(v, "meta", skillDetails(v.a), cardWidth-28, 16, 33)
					if utf8.RuneCountInString(text) > utf8.RuneCountInString(longestDesc) {
						longest, longestDesc = v, text
					}
					for _, rarity := range config.UpgradeRarities {
						up := catalogUpgrade(v.class, v.skill, rarity)
						check(v, "catalog modifier "+rarity, up, 491, 16, 32)
						// Check the more constrained actual reward card with
						// current→after comparison as well (73 px).
						check(v, "upgrade reward "+rarity, up, cardWidth-32, 18, 73)
					}
					// Equipped inventory uses the same wrapping and bounded area.
					invWidth := min(int32(960), int32(dims[0])-40)
					contentWidth := invWidth - invWidth/3 - 44
					var total int32
					for n := int32(16); n >= 11; n-- {
						total = 0
						for _, line := range skillTooltip(v.hero, v.skill, v.a) {
							total += int32(len(wrapSkillText(line, contentWidth, n)))*(n+3) + 2
						}
						if total <= 194 || n == 11 {
							break
						}
					}
					if total > 194 {
						overflow++
						t.Logf("OVERFLOW %s %s/%s %s inventory height=%d", lang, v.class, v.skill, v.modifier, total)
					}
					// Hotbar tooltip height is dynamic, but still must remain
					// on-screen at the minimum supported resolution.
					hotWidth := min(810, int32(dims[0])-36)
					hotHeight := int32(16)
					for _, line := range skillTooltip(v.hero, v.skill, v.a) {
						hotHeight += hintHeight(line, hotWidth)
					}
					if int32(screenHotbar().bounds.Y)-hotHeight-54 < 0 {
						overflow++
						t.Logf("OVERFLOW %s %s/%s %s hotbar height=%d", lang, v.class, v.skill, v.modifier, hotHeight)
					}
				}
				t.Logf("native %s %d variants %d fitted blocks overflow=%d minimum font=%d, longest card %s/%s %d chars", lang, len(vs), count, overflow, minFont, longest.skill, longest.modifier, utf8.RuneCountInString(longestDesc))
				if os.Getenv("DUNGEONFORGE_SCREENSHOTS") != "" {
					rl.BeginDrawing()
					rl.ClearBackground(ink)
					drawRewardCard(longest.hero, p.Reward{Skill: longest.skill}, "1", l.animatedCard(9, false, 0), false, rewardReveal{})
					// Draw the longest newly clarified modifier as a real reward.
					f := p.PlayerState{Class: p.Ranger, Skills: map[p.AbilitySlot]p.SkillID{p.SlotQ: p.RoyalFalcon}}
					drawRewardCard(f, p.Reward{Upgrade: p.Upgrade{Ability: p.RoyalFalcon, Rarity: "Epic"}}, "2", l.animatedCard(9, false, 1), false, rewardReveal{})
					c := p.PlayerState{Class: p.Cleric, Skills: map[p.AbilitySlot]p.SkillID{p.SlotQ: p.JudgmentBell}}
					drawRewardCard(c, p.Reward{Upgrade: p.Upgrade{Ability: p.JudgmentBell, Rarity: "Legendary"}}, "3", l.animatedCard(9, false, 2), false, rewardReveal{})
					captureMenu(t, fmt.Sprintf("skill-text-worst-%s-%d", lang, dims[0]))
					rl.EndDrawing()
					if lang == "ru" && dims[0] == 800 {
						for _, v := range vs {
							if v.skill != p.PilgrimOil || v.modifier != "all" {
								continue
							}
							rl.BeginDrawing()
							rl.ClearBackground(ink)
							drawRewardCard(v.hero, p.Reward{Skill: v.skill}, "1", l.animatedCard(9, false, 0), false, rewardReveal{})
							drawRewardCard(f, p.Reward{Upgrade: p.Upgrade{Ability: p.RoyalFalcon, Rarity: "Epic"}}, "2", l.animatedCard(9, false, 1), false, rewardReveal{})
							drawRewardCard(c, p.Reward{Upgrade: p.Upgrade{Ability: p.JudgmentBell, Rarity: "Legendary"}}, "3", l.animatedCard(9, false, 2), false, rewardReveal{})
							captureMenu(t, "skill-text-oil-all-ru-800")
							rl.EndDrawing()
							break
						}
					}
				}
				if overflow != 0 {
					t.Errorf("%s native overflow count %d (see exact blocks above)", lang, overflow)
				}
			}
		})
	}
}
