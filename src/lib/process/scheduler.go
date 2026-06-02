package process

import (
	"fmt"

	"github.com/lazebird/xlauncher/src/lib/config"
)

// ResolveStartOrder performs topological sort on programs based on DependsOn.
// Returns batches of programs that can be started in parallel within each batch,
// sequentially across batches.
func ResolveStartOrder(programs []config.ProgramDef) ([][]config.ProgramDef, error) {
	depMap := make(map[string][]string, len(programs))
	progMap := make(map[string]config.ProgramDef, len(programs))
	for _, p := range programs {
		progMap[p.ID] = p
		if len(p.DependsOn) > 0 {
			depMap[p.ID] = p.DependsOn
		}
	}

	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := make(map[string]int, len(programs))
	order := make([]string, 0, len(programs))

	var dfs func(id string) error
	dfs = func(id string) error {
		color[id] = gray
		for _, dep := range depMap[id] {
			switch color[dep] {
			case gray:
				return fmt.Errorf("cycle detected: %s -> %s", id, dep)
			case white:
				if err := dfs(dep); err != nil {
					return err
				}
			}
		}
		color[id] = black
		order = append(order, id)
		return nil
	}

	for _, p := range programs {
		if color[p.ID] == white {
			if err := dfs(p.ID); err != nil {
				return nil, err
			}
		}
	}

	// Convert topological order to levels (parallel batches).
	level := make(map[string]int, len(order))
	maxLevel := 0
	for _, id := range order {
		l := 0
		for _, dep := range depMap[id] {
			if level[dep]+1 > l {
				l = level[dep] + 1
			}
		}
		level[id] = l
		if l > maxLevel {
			maxLevel = l
		}
	}

	batches := make([][]config.ProgramDef, maxLevel+1)
	for _, p := range programs {
		l := level[p.ID]
		batches[l] = append(batches[l], p)
	}
	return batches, nil
}
