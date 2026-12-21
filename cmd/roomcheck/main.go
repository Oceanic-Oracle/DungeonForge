package main

import (
	"flag"
	"fmt"
	"log"
	"slices"

	"dungeonforge/internal/dungeon"
)

type distribution map[dungeon.DangerBand]int

func main() {
	first := flag.Int64("seed", 1, "first maze seed")
	count := flag.Int("count", 1, "number of consecutive seeds")
	flag.Parse()
	if *count < 1 {
		log.Fatal("positive count required")
	}
	fmt.Printf("maze v%d first=%d count=%d\n", dungeon.MazeVersion, *first, *count)
	stats := map[string]distribution{}
	directScores, bypassScores := map[int]int{}, map[int]int{}
	lengths := map[int]int{}
	totals := map[int]int{}
	violations, retries, fallback, safe := 0, 0, 0, 0
	for i := 0; i < *count; i++ {
		seed := *first + int64(i)
		g, err := dungeon.GenerateMaze(seed)
		if err != nil {
			log.Fatalf("seed=%d %v", seed, err)
		}
		retries += len(g.Rejections)
		if g.Fallback {
			fallback++
			fmt.Printf("fallback seed=%d\n", seed)
		}
		d := (*dungeon.Dungeon)(&g.Layout)
		scores := map[*dungeon.Room]int{}
		for _, r := range d.Rooms {
			danger, err := r.InitialDanger()
			if err != nil {
				log.Fatalf("seed=%d room=%s %v", seed, r.ID, err)
			}
			if !r.Combat() {
				safe++
				continue
			}
			if danger.Band == "" {
				log.Fatalf("empty fight seed=%d room=%s", seed, r.ID)
			}
			scores[r] = danger.Score
			record := func(key string) {
				if stats[key] == nil {
					stats[key] = distribution{}
				}
				stats[key][danger.Band]++
			}
			record("all")
			if danger.Horde {
				record("horde")
			}
			if r.Role == dungeon.RoleFinal {
				record("final")
			}
			traits := []string{}
			for _, s := range r.Spawns {
				if s.Trait != "" && !slices.Contains(traits, string(s.Trait)) {
					traits = append(traits, string(s.Trait))
					record(string(s.Trait))
				}
			}
			if len(traits) > 0 {
				record("trait")
			}
			if *count == 1 {
				fmt.Printf("%s %s center=%v role=%s score=%d %s horde=%t traits=%v groups=%+v\n", r.ID, r.Name, r.Bounds.Center(), r.Role, danger.Score, danger.Band, danger.Horde, traits, danger.Groups)
			}
		}
		short, long, err := d.OpeningPaths()
		if err != nil {
			log.Fatalf("seed=%d %v", seed, err)
		}
		direct := scores[short[0]]
		directScores[direct]++
		var detour []int
		sum, peak := 0, 0
		for _, r := range long {
			v := scores[r]
			bypassScores[v]++
			detour = append(detour, v)
			sum += v
			peak = max(peak, v)
		}
		lengths[len(long)]++
		totals[sum]++
		if direct <= peak {
			violations++
		}
		if i < 5 || direct <= peak {
			fmt.Printf("seed=%d short=%s/%d bypass=%v sum=%d\n", seed, short[0].ID, direct, detour, sum)
		}
	}
	for _, key := range []string{"all", "horde", "trait", "trail", "thunder", "commander", "final"} {
		s := stats[key]
		fmt.Printf("%s low=%d medium=%d high=%d\n", key, s[dungeon.Low], s[dungeon.Medium], s[dungeon.High])
	}
	fmt.Printf("short=%v bypass=%v\n", directScores, bypassScores)
	fmt.Printf("noncombat=%d retries=%d fallback=%d violations=%d lengths=%v sums=%v\n", safe, retries, fallback, violations, lengths, totals)
}
