package simulation

import (
	"fmt"
	"os"
	"strings"
	"testing"

	p "dungeonforge/internal/protocol"
)

var openingParties = [][]p.ClassID{{p.Guardian}, {p.Ranger}, {p.Cleric}, {p.Guardian, p.Ranger}, auditClasses}

type openingRow struct {
	control [2]battleSample
	runs    [4][2]passage
}
type openingSeed struct {
	groups string
	rows   [5]openingRow
}

func TestOpeningReport(t *testing.T) {
	if os.Getenv("DF_OPENING") == "" {
		t.Skip("DF_OPENING=1")
	}
	var all [40]openingSeed
	t.Run("seeds", func(t *testing.T) {
		for i := range all {
			t.Run(fmt.Sprint(i+1), func(t *testing.T) {
				t.Parallel()
				m := studyMaze(int64(i + 1))
				s := &all[i]
				for _, path := range m.opening {
					for _, r := range path {
						for _, v := range r.Spawns {
							s.groups += map[p.EnemyKind]string{p.SkeletonWarrior: "W", p.SkeletonArcher: "A", p.SkeletonCleric: "C"}[v.Kind]
						}
						s.groups += "/"
					}
				}
				for j, party := range openingParties {
					row := &s.rows[j]
					for k, path := range m.opening {
						row.control[k] = m.battle(t, party, path, m.start, journey{}, false, false)
						for mode := range row.runs {
							if mode == weakerArrows && k == 0 {
								row.runs[mode][k] = row.runs[withDash][k]
								continue
							}
							row.runs[mode][k] = m.runOpening(t, party, k, mode)
						}
					}
				}
			})
		}
	})
	if t.Failed() {
		return
	}
	for i, s := range all {
		t.Log("group", i+1, s.groups)
	}
	for _, start := range []int{0, 20} {
		for j, name := range []string{"Ст", "Сл", "Кл", "2", "3"} {
			var control [2]int
			for _, s := range all[start : start+20] {
				for k, b := range s.rows[j].control {
					if b.timeout != 0 {
						t.Fatal("control timeout")
					}
					control[k] += 1 - b.loss
				}
			}
			t.Logf("base |%d|%s|%d|%d|", start+1, name, control[0], control[1])
			for mode, label := range []string{"Б", "М", "Р", "Э"} {
				var paired [2]int
				n := 0
				for _, s := range all[start : start+20] {
					pair := s.rows[j].runs[mode]
					if pair[0].won && pair[1].won {
						n++
						for k, r := range pair {
							paired[k] += r.walk + r.fight
						}
					}
				}
				var line strings.Builder
				fmt.Fprintf(&line, "|%d|%s|%s|", start+1, name, label)
				for k, branch := range []string{"П", "О"} {
					var totals [3]hall
					wins, stalls, walk, fight, falls, wonFalls, damage := 0, 0, 0, 0, 0, 0, 0
					for seed, s := range all[start : start+20] {
						r := s.rows[j].runs[mode][k]
						if r.stuck {
							stalls++
							t.Log("stuck", seed+start+1, name, label, branch, r)
						}
						if r.won {
							wins++
							walk += r.walk
							fight += r.fight
						}
						for i, a := range r.rooms {
							x := &totals[i]
							x.entered += a.entered
							x.left += a.left
							x.in += a.in
							x.out += a.out
							x.dashes += a.dashes
							falls += a.entered - a.left
							if r.won {
								wonFalls += a.entered - a.left
							}
							damage += a.in - a.out
							for q := range a.hits {
								x.hits[q] += a.hits[q]
								x.damage[q] += a.damage[q]
							}
						}
					}
					fmt.Fprintf(&line, "%d/%d|%s|%d/%d|%.1f|", wins, stalls, seconds(wins, walk, fight, walk+fight), falls, wonFalls, float64(damage)/20)
					for i, a := range totals {
						if k == 0 && i > 0 {
							break
						}
						t.Logf("hall |%d|%s|%s|%s%d|%d/%d|%d/%d|%d/%d|%d/%d|%d/%d|%d/%d|%d/%d|%d|", start+1, name, label, branch, i+1, a.entered, a.left, a.in, a.out, a.hits[0], a.damage[0], a.hits[1], a.damage[1], a.hits[2], a.damage[2], a.hits[3], a.damage[3], a.hits[4], a.damage[4], a.dashes)
					}
				}
				t.Logf("path %s%d|%s|", line.String(), n, seconds(n, paired[0], paired[1]))
			}
		}
	}
}
func seconds(n int, ticks ...int) string {
	if n == 0 {
		return "—"
	}
	var s []string
	for _, v := range ticks {
		s = append(s, fmt.Sprintf("%.1f", float64(v)/float64(30*n)))
	}
	return strings.Join(s, "/")
}
