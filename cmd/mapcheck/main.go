package main

import (
	"crypto/sha256"
	"dungeonforge/internal/dungeon"
	"dungeonforge/internal/protocol"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"slices"
	"time"
)

func main() {
	n := flag.Int("count", 10000, "seed count")
	mode := flag.String("map", "generated", "generated or maze")
	first := flag.Int64("seed", 1, "first seed")
	var totals mazeTotals
	flag.Parse()
	generate := dungeon.Generate
	if *mode == "maze" {
		generate = dungeon.GenerateMaze
	} else if *mode != "generated" {
		log.Fatal("unknown mode")
	}
	var ranges [5][2]int
	schemes := map[[32]byte]bool{}
	maxBytes, failures := 0, 0
	if *n < 1 {
		log.Fatal("positive count required")
	}
	unique := map[[32]byte]bool{}
	elapsed := make([]time.Duration, *n)
	retries, fallback := 0, 0
	reasons := map[string]int{}
	for i := range elapsed {
		start := time.Now()
		g, err := generate(*first + int64(i))
		elapsed[i] = time.Since(start)
		if err != nil {
			log.Printf("seed=%d %v", *first+int64(i), err)
			failures++
			continue
		}
		if g.Fallback {
			fallback++
		}
		retries += len(g.Rejections)
		if *mode == "maze" {
			s, err := dungeon.CheckMaze(g.Layout)
			if err != nil {
				log.Printf("seed=%d %v", *first+int64(i), err)
				failures++
				continue
			}
			for k, v := range []int{s.Rooms, s.Edges, s.Springs, s.Distance, s.OnPath} {
				if i == failures || v < ranges[k][0] {
					ranges[k][0] = v
				}
				ranges[k][1] = max(v, ranges[k][1])
			}
			d := (*dungeon.Dungeon)(&g.Layout)
			totals.add(d, *n == 1)
			schemes[topology(d)] = true
			raw, err := json.Marshal(d.Public())
			if err != nil {
				log.Fatal(err)
			}
			maxBytes = max(maxBytes, len(raw))
		}
		for j, why := range g.Rejections {
			fmt.Printf("seed=%d attempt=%d rejection=%s\n", *first+int64(i), j, why)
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
	if *mode == "maze" {
		fmt.Printf("combats=%d high=%d springs=%d altarEdges=%s extraEdges=%s\n", totals.combats, totals.high, totals.springs, summary(totals.distance), summary(totals.extra))
		fmt.Printf("topologies=%d rooms=%v edges=%v fountains=%v shortestEdges=%v pathFountains=%v maxMapBytes=%d\n", len(schemes), ranges[0], ranges[1], ranges[2], ranges[3], ranges[4], maxBytes)
	}
	slices.Sort(elapsed)
	fmt.Printf("seeds=%d errors=%d unique=%d retries=%d fallback=%d reasons=%v median=%s p95=%s\n", *n, failures, len(unique), retries, fallback, reasons, elapsed[(*n-1)/2], elapsed[(*n*95-1)/100])
	if failures > 0 {
		log.Fatal("map validation failed")
	}
}

// Color refinement gives a conservative count independent of IDs, geometry and content.
func topology(d *dungeon.Dungeon) [32]byte {
	ids := map[protocol.RoomID]int{}
	for i, r := range d.Rooms {
		ids[r.ID] = i
	}
	adj := make([][]int, len(ids))
	for _, e := range d.Transitions {
		a, b := ids[e.From], ids[e.To]
		adj[a] = append(adj[a], b)
		adj[b] = append(adj[b], a)
	}
	colors := make([]uint64, len(ids))
	for range 8 {
		next := make([]uint64, len(ids))
		for i, neighbors := range adj {
			var buf [4]uint64
			v := buf[:0]
			for _, j := range neighbors {
				v = append(v, colors[j])
			}
			slices.Sort(v)
			h := colors[i] + 1
			for _, c := range v {
				h = (h * 1099511628211) ^ c
			}
			next[i] = h
		}
		colors = next
	}
	slices.Sort(colors)
	var data []byte
	for _, c := range colors {
		data = binary.LittleEndian.AppendUint64(data, c)
	}
	return sha256.Sum256(data)
}
