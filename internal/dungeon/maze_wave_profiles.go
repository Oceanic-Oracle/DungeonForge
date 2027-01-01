package dungeon

import (
	"cmp"
	"slices"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// Profiles are private generation choices, not a new game mechanic or wire
// field. All use already-existing enemies, with the same nested 3/5/7 roster
// and danger tuple as the v18 recipe they replace.
type mazeWaveProfile uint8

const (
	waveMelee mazeWaveProfile = iota
	waveRanged
	waveSupport
	waveMixed
	waveProfileCount
)

// Nil melee/mixed entries reuse the original formation; nil ranged/support
// entries mean the exact danger tuple cannot express that authored profile.
// Keep control enemies (spirit + spearman) at most one, healers at most one,
// at most two archers/warriors/ghouls and one skull. In particular a healer
// is not simply added on top of a previously budgeted formation.
var mazePackVariants = [][waveProfileCount][]p.EnemyKind{
	{
		waveRanged: {p.Spirit, rat, rat, W, rat, p.Ghoul, skull},
		waveMixed:  {p.Ghoul, rat, rat, W, rat, p.Spirit, skull},
	},
	{
		waveRanged:  {A, rat, rat, p.Ghoul, rat, spear, W},
		waveSupport: {spear, rat, rat, p.Ghoul, rat, A, C},
	},
	{
		waveSupport: {C, rat, rat, A, rat, W, skull},
	},
	{
		waveMelee:   {p.Ghoul, p.Ghoul, rat, W, rat, p.Spirit, W},
		waveRanged:  {p.Spirit, p.Ghoul, rat, W, rat, p.Ghoul, W},
		waveSupport: {p.Ghoul, p.Ghoul, rat, W, rat, C, skull},
	},
	{
		waveMelee:   {spear, rat, rat, p.Ghoul, W, A, skull},
		waveRanged:  {A, rat, rat, W, skull, A, p.Spirit},
		waveSupport: {A, rat, rat, C, skull, A, p.Ghoul},
	},
	{
		waveRanged:  {p.Spirit, skull, rat, A, rat, A, W},
		waveSupport: {p.Ghoul, skull, rat, spear, rat, A, C},
		waveMixed:   {p.Spirit, skull, rat, A, rat, A, W},
	},
	{
		waveRanged: {p.Spirit, skull, rat, W, rat, p.Ghoul, W},
		waveMixed:  {p.Spirit, skull, rat, W, rat, p.Ghoul, W},
	},
	{
		waveMelee:  {p.Ghoul, rat, rat, W, rat, A, p.Spirit},
		waveRanged: {p.Spirit, rat, rat, W, rat, A, A},
	},
	{
		waveRanged:  {p.Spirit, W, rat, p.Ghoul, rat, A, W},
		waveSupport: {C, skull, rat, A, rat, W, A},
		waveMixed:   {p.Spirit, W, rat, p.Ghoul, rat, A, W},
	},
	{
		waveRanged:  {p.Spirit, rat, rat, W, A, A, rat},
		waveSupport: {p.Ghoul, rat, rat, A, C, A, rat},
	},
	{
		waveSupport: {W, rat, rat, A, rat, C, skull},
	},
}

func mazeWavePack(recipe int, profile mazeWaveProfile) []p.EnemyKind {
	if kinds := mazePackVariants[recipe][profile]; kinds != nil {
		return kinds
	}
	if profile == waveMelee || profile == waveMixed {
		return mazePacks[recipe]
	}
	return nil
}

// Validate both the original rows and explicitly authored equal-budget
// alternatives. Classic hordes and training never enter this branch.
func validMazeWavePack(kinds []p.EnemyKind) bool {
	// Only the two exact, equal-tier rewrites of actual v18 formations are
	// accepted; special packs never allow a new healer/control combination.
	if slices.Contains(kinds, p.CaveSpider) || slices.Contains(kinds, p.PossessedKnight) {
		for _, row := range campaignMobileWaves {
			if slices.Equal(kinds, row) {
				return true
			}
		}
		return false
	}

	for recipe, original := range mazePacks {
		if slices.Equal(kinds, original) {
			return true
		}
		for _, variant := range mazePackVariants[recipe] {
			if variant != nil && slices.Equal(kinds, variant) {
				return true
			}
		}
	}
	return false
}

func mazeWaveDanger(kinds []p.EnemyKind) [p.MaxParty]int {
	var score [p.MaxParty]int
	for i := range score {
		var spawns [7]Spawn
		n := config.MazeWaveLimit(i + 1)
		for j := range spawns[:n] {
			spawns[j].Kind = kinds[j]
		}
		g, _ := groupDanger(spawns[:n])
		score[i] = g.Total()
	}
	return score
}

// Keep the opening two original light packs. Within the selected old
// recipes, reserve the strongest solo recipe for a mixed culmination (the
// duo and trio scores break ties); weave weaker and stronger middle packs
// instead of making every reinforcement another difficulty increase.
// Alternating ranged pressure, melee rush, and support gives different
// decisions even with the same number of opponents. Prefer an actual
// solo healer where the selected old budgets allow one, otherwise add the
// existing cleric only in a compatible duo or trio prefix.
func composeMazeWaves(selected []int) [][]p.EnemyKind {
	packs := make([][]p.EnemyKind, len(selected))
	for i := 0; i < 2; i++ {
		packs[i] = mazePacks[selected[i]]
	}
	rest := slices.Clone(selected[2:])
	slices.SortStableFunc(rest, func(a, b int) int {
		x, y := mazeWaveDanger(mazePacks[a]), mazeWaveDanger(mazePacks[b])
		if c := cmp.Compare(x[0], y[0]); c != 0 {
			return c
		}
		return cmp.Compare(x[1]+x[2], y[1]+y[2])
	})
	final := rest[len(rest)-1]
	middle := rest[:len(rest)-1]
	order := make([]int, 0, len(rest))
	for len(middle) > 0 {
		order = append(order, middle[0])
		middle = middle[1:]
		if len(middle) > 0 {
			order = append(order, middle[len(middle)-1])
			middle = middle[:len(middle)-1]
		}
	}
	order = append(order, final)

	// A cleric within the first three members is best. A later prefix is
	// useful in co-op without modifying the solo recipe's difficulty.
	support := -1
	bestPrefix := 8
	for i, recipe := range order {
		variant := mazeWavePack(recipe, waveSupport)
		if pos := slices.Index(variant, C); pos >= 0 && pos < bestPrefix {
			support, bestPrefix = i, pos
		}
	}
	ranged, melee := -1, -1
	for i, recipe := range order[:len(order)-1] {
		if i != support && mazeWavePack(recipe, waveRanged) != nil {
			ranged = i
			break
		}
	}
	for i := range order[:len(order)-1] {
		if i != support && i != ranged {
			melee = i
			break
		}
	}

	previous := waveMixed
	for i, recipe := range order {
		profile := waveMixed
		switch {
		case i == support:
			profile = waveSupport
		case i == len(order)-1:
			// A distinct mixed final pack with the highest selected solo
			// budget, unless that slot is also the best support candidate.
		case i == ranged:
			profile = waveRanged
		case i == melee:
			profile = waveMelee
		default:
			for _, candidate := range []mazeWaveProfile{waveRanged, waveMelee, waveMixed} {
				if candidate != previous && mazeWavePack(recipe, candidate) != nil {
					profile = candidate
					break
				}
			}
		}
		packs[i+2] = mazeWavePack(recipe, profile)
		previous = profile
	}
	return packs
}

var campaignMobileWaves = func() [][]p.EnemyKind {
	var approved [][]p.EnemyKind
	for i, base := range mazePacks {
		list := [][]p.EnemyKind{base}
		for _, v := range mazePackVariants[i] {
			if v != nil {
				list = append(list, v)
			}
		}
		for _, row := range list {
			for _, role := range []p.EnemyKind{p.CaveSpider, p.PossessedKnight} {
				if res, _ := mobileWaveVariant(row, role); res != nil {
					approved = append(approved, res)
				}
			}
		}
	}
	return approved
}()
