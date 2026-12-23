package main

import (
	"context"
	"flag"
	"fmt"
	"slices"
	"time"

	"github.com/toney8/wiki-aboard/internal/pack"
	"github.com/toney8/wiki-aboard/internal/server"
	"github.com/toney8/wiki-aboard/internal/textnorm"
)

func retrieval(args []string) error {
	fs := flag.NewFlagSet("retrieval", flag.ExitOnError)
	file := fs.String("pack", "", "pack to search")
	qs := fs.String("questions", "eval/retrieval/climate_en.jsonl", "question file")
	verbose := fs.Bool("v", false, "list the misses")
	fs.Parse(args)
	questions, err := load(*qs)
	if err != nil {
		return err
	}
	p, err := pack.Open(*file)
	if err != nil {
		return err
	}
	defer p.Close()
	ctx := context.Background()
	type method struct {
		name string
		f    func(context.Context, string, int) ([]pack.Hit, error)
	}
	fmt.Printf("%-6s %-7s %6s  %12s  %14s  %10s  %9s\n", "split", "method", "budget", "answer found", "right article", "avg tokens", "median ms")
	for _, split := range []string{"dev", "test"} {
		for _, budget := range []int{300, 600, 900} {
			for _, m := range []method{{"head", p.Head}, {"search", p.Search}} {
				var n, found, first, tokens int
				var ms []float64
				for _, q := range questions {
					if q.Split != split {
						continue
					}
					n++
					t := time.Now()
					hits, err := m.f(ctx, q.Q, budget)
					if err != nil {
						return err
					}
					ms = append(ms, float64(time.Since(t).Microseconds())/1000)
					text := server.Format(hits)
					tokens += textnorm.EstimateTokens(text)
					body := ""
					for _, h := range hits {
						body += h.Title + "\n" + h.Text + "\n"
					}
					if len(hits) > 0 && hits[0].Title == q.Article {
						first++
					}
					if q.in(body) {
						found++
					} else if *verbose {
						fmt.Printf("   miss (%s, %d): %s\n", m.name, budget, q.Q)
					}
				}
				if n == 0 {
					continue
				}
				slices.Sort(ms)
				fmt.Printf("%-6s %-7s %6d  %8d/%-3d  %10d/%-3d  %10d  %9.1f\n", split, m.name, budget, found, n, first, n, tokens/n, ms[len(ms)/2])
			}
		}
	}
	return nil
}
