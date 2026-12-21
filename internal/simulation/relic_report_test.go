package simulation

import (
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"os"
	"slices"
	"sync"
	"testing"
)

// The pre-chest baseline keeps the first three finds equipped.
func controlRelics() (r p.Relics) {
	for k := p.Fang + 1; k < p.RelicCount; k++ {
		r.Best[k] = 3
	}
	return
}
func grantControl(r *p.Relics, seed int64, id roomID, prior int) {
	receiveRelic(r, rollRelicTypes(seed, id, prior, 4), slices.Index(r.Slots[:], 0))
}
func TestRelicReport(t *testing.T) {
	if os.Getenv("DF_RELICS") == "" {
		t.Skip("DF_RELICS=1")
	}
	type result struct {
		plans                              [4]shardRun
		first, slots, dupes, equal, unique int
		ranks                              [4]int
	}
	var runs [2][10000]result
	modes := [2]string{"blind", "care"}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := i; j < 10000; j += 8 {
				m := studyMaze(int64(j + 1))
				for idx, mode := range modes {
					out := &runs[idx][j]
					seen := map[roomID]bool{}
					r := controlRelics()
					for i := range out.plans {
						out.plans[i].r = controlRelics()
					}
					prior := 0
					for _, id := range m.walk(mode).path {
						if seen[id] || (*d.Dungeon)(&m.layout).Room(id).Role != d.RoleCombat {
							continue
						}
						seen[id] = true
						if m.hints[id].Bones == 3 {
							grantControl(&r, m.seed, id, prior)
							drop := r.History[len(r.History)-1]
							if out.first == 0 {
								out.first = prior + 1
							}
							out.ranks[drop.Rank]++
							if drop.Previous == 0 {
								out.unique++
							}
							if drop.Previous == drop.Rank {
								out.equal++
							}
							if drop.Previous >= drop.Rank {
								out.dupes++
							}
							if drop.Equipped {
								out.slots++
							}
						}
						for i, cost := range []int{0, 2, 3, 4} {
							out.plans[i].step(m.seed, id, prior, m.hints[id].Bones == 3, cost)
						}
						prior++
					}
				}
			}
		}()
	}
	wg.Wait()
	for i, mode := range modes {
		var first series
		var ranks, slots [4]int
		var dupes, total, equal, full, unique int
		for _, v := range runs[i] {
			if v.first > 0 {
				first = append(first, v.first)
			}
			slots[v.slots]++
			for k, n := range v.ranks {
				ranks[k] += n
				total += n
			}
			dupes += v.dupes
			equal += v.equal
			unique += v.unique
			if v.unique == 4 {
				full++
			}
		}
		t.Logf("%s first p10/50/90=%s ranks I/II/III=%v total=%d new=%d upgrades=%d equal=%d weaker=%d duplicates=%.2f%% slots 0/1/2/3=%v complete=%d", mode, first.quant(), ranks[1:], total, unique, total-dupes-unique, equal, dupes-equal, 100*float64(dupes)/float64(total), slots, full)
		for plan, cost := range []int{0, 2, 3, 4} {
			var firstBuy, left series
			var sum [10]int
			for j := range runs[i] {
				v := &runs[i][j].plans[plan]
				if v.first > 0 {
					firstBuy = append(firstBuy, v.first)
					left = append(left, v.fights-v.first)
				}
				if v.power() == 9 {
					sum[0]++
				}
				if v.r.Complete() {
					sum[1]++
				}
				sum[2] += v.r.Shards
				if v.waste > 0 {
					sum[3]++
				}
				sum[4] += v.waste
				if v.fights >= 5 {
					sum[5]++
					sum[6] += v.five
				}
				if v.fights >= 12 {
					sum[7]++
					sum[8] += v.twelve
				}
				sum[9] += v.power()
			}
			t.Logf("%s cost=%d bought=%d first=%s left=%s max3/full/shards/wastedRuns/waste/n5/p5/n12/p12/end=%v", mode, cost, len(firstBuy), firstBuy.quant(), left.quant(), sum)
		}
	}
}

type shardRun struct {
	r                                  p.Relics
	first, fights, five, twelve, waste int
	fourth, offers, taken              int
	count                              p.Relic
}

func (v *shardRun) power() int {
	n := 0
	for _, k := range v.r.Slots {
		n += int(v.r.Best[k])
	}
	return n
}

func (v *shardRun) step(seed int64, id roomID, prior int, high bool, cost int) {
	v.fights++
	r := &v.r
	if high {
		if r.Complete() {
			v.waste++
		}
		if v.count == 0 {
			grantControl(r, seed, id, prior)
		} else {
			drop := rollRelicTypes(seed, id, prior, v.count)
			slot := -1
			v.offers++
			if r.Best[drop.Kind] == 0 {
				slot = 2
				for i, k := range r.Slots {
					if k == 0 {
						slot = i
						break
					}
				}
				if r.Slots[slot] != 0 && v.fourth == 0 {
					v.fourth = v.fights
				}
			}
			receiveRelic(r, drop, slot)
			if r.History[len(r.History)-1].Room == id {
				v.taken++
			}
		}
		for cost > 0 && r.Shards >= cost {
			var pick p.Relic
			for _, k := range r.Slots {
				if k != 0 && r.Best[k] < 3 && (pick == 0 || r.Best[k] < r.Best[pick]) {
					pick = k
				}
			}
			if pick == 0 {
				for k := p.Feather; k < p.RelicCount; k++ {
					if r.Best[k] > 0 && r.Best[k] < 3 {
						pick = k
						break
					}
				}
			}
			if !improveRelic(r, pick, cost) {
				break
			}
			if v.first == 0 {
				v.first = v.fights
			}
		}
	}
	if v.fights == 5 {
		v.five = v.power()
	}
	if v.fights == 12 {
		v.twelve = v.power()
	}
}

func TestRelicComparison(t *testing.T) {
	if os.Getenv("DF_RELICS") == "" {
		t.Skip("DF_RELICS=1")
	}
	modes := []string{"blind", "care"}
	var runs [2][2][10000]shardRun
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := i; j < 10000; j += 8 {
				m := studyMaze(int64(j + 1))
				for idx, mode := range modes {
					path := m.walk(mode).path
					for a, n := range []p.Relic{4, 8} {
						v := &runs[idx][a][j]
						v.count = n
						// Exclude the absent types from Complete in the four-type control.
						if n == 4 {
							v.r = controlRelics()
						}
						seen := map[roomID]bool{}
						for _, id := range path {
							if seen[id] || (*d.Dungeon)(&m.layout).Room(id).Role != d.RoleCombat {
								continue
							}
							seen[id] = true
							v.step(m.seed, id, v.fights, m.hints[id].Bones == 3, 3)
						}
					}
				}
			}
		}()
	}
	wg.Wait()
	for i, mode := range modes {
		for a := 0; a < 2; a++ {
			var fourth, buy, left series
			var maxed, full, shards, wasted, waste, offers, taken int
			for j := range runs[i][a] {
				v := &runs[i][a][j]
				if v.fourth > 0 {
					fourth = append(fourth, v.fourth)
				}
				if v.first > 0 {
					buy = append(buy, v.first)
					left = append(left, v.fights-v.first)
				}
				if v.power() == 9 {
					maxed++
				}
				if v.r.Complete() {
					full++
				}
				shards += v.r.Shards
				if v.waste > 0 {
					wasted++
				}
				waste += v.waste
				offers += v.offers
				taken += v.taken
			}
			t.Logf("%s n%d offers %d taken %d fourth %d %s bought %d %s left %s max %d full %d shards %d wasted %d waste %d", mode, 4+4*a, offers, taken, len(fourth), fourth.quant(), len(buy), buy.quant(), left.quant(), maxed, full, shards, wasted, waste)
		}
	}
}
