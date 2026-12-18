package main

import (
	"crypto/sha256"
	"dungeonforge/internal/dungeon"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"slices"
	"time"
)

func main() {
	n := flag.Int("count", 10000, "seed count")
	flag.Parse()
	if *n < 1 {
		log.Fatal("positive count required")
	}
	unique := map[[32]byte]bool{}
	elapsed := make([]time.Duration, *n)
	retries, fallback := 0, 0
	reasons := map[string]int{}
	for i := range elapsed {
		start := time.Now()
		g, err := dungeon.Generate(int64(i + 1))
		elapsed[i] = time.Since(start)
		if err != nil {
			log.Fatalf("seed=%d %v", i+1, err)
		}
		if g.Fallback {
			fallback++
		}
		retries += g.Attempt
		for j, why := range g.Rejections {
			fmt.Printf("seed=%d attempt=%d rejection=%s\n", i+1, j, why)
			reasons[why]++
		}
		// Include private encounter plans and collision geometry, omit cosmetic rotation.
		for k := range g.Layout.Props {
			if g.Layout.Props[k].Kind == dungeon.Brazier {
				g.Layout.Props[k].Yaw = 0
			}
		}
		data, err := json.Marshal(g.Layout)
		if err != nil {
			log.Fatal(err)
		}
		unique[sha256.Sum256(data)] = true
	}
	slices.Sort(elapsed)
	fmt.Printf("seeds=%d unique=%d retries=%d fallback=%d reasons=%v median=%s p95=%s\n", *n, len(unique), retries, fallback, reasons, elapsed[(*n-1)/2], elapsed[(*n*95-1)/100])
}
