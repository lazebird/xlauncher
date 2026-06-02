package config

import (
	"fmt"
)

// Validate checks the configuration for required fields and logical errors.
// Returns an error describing the first problem found.
func (c *LauncherConfig) Validate() error {
	if len(c.Programs) == 0 {
		return fmt.Errorf("at least one program is required")
	}

	ids := make(map[string]int)
	for i, p := range c.Programs {
		if p.ID == "" {
			return fmt.Errorf("program[%d].id is required", i)
		}
		if _, dup := ids[p.ID]; dup {
			return fmt.Errorf("duplicate program id: %s", p.ID)
		}
		ids[p.ID] = i

		if p.Cmd == "" {
			return fmt.Errorf("program %q: cmd is required", p.ID)
		}

		if p.HealthCheck != nil {
			switch p.HealthCheck.Type {
			case HealthCheckTCP, HealthCheckHTTP, HealthCheckNone:
			default:
				return fmt.Errorf("program %q: invalid health check type %q", p.ID, p.HealthCheck.Type)
			}
			if p.HealthCheck.Type == HealthCheckHTTP && p.HealthCheck.URL == "" {
				return fmt.Errorf("program %q: http health check requires url", p.ID)
			}
			if p.HealthCheck.Type == HealthCheckTCP && p.HealthCheck.Port == 0 && p.Port == 0 {
				return fmt.Errorf("program %q: tcp health check requires port or program.port", p.ID)
			}
		}

		if p.Restart != nil {
			switch p.Restart.Mode {
			case RestartAlways, RestartOnFail, RestartNever:
			default:
				return fmt.Errorf("program %q: invalid restart mode %q", p.ID, p.Restart.Mode)
			}
		}
	}

	// Check for circular dependencies.
	if err := detectCycle(c.Programs); err != nil {
		return fmt.Errorf("dependency cycle: %w", err)
	}

	return nil
}

// detectCycle returns an error if a dependency cycle exists among programs.
func detectCycle(programs []ProgramDef) error {
	depMap := make(map[string][]string, len(programs))
	for _, p := range programs {
		depMap[p.ID] = p.DependsOn
	}

	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := make(map[string]int, len(programs))

	var dfs func(id string) error
	dfs = func(id string) error {
		color[id] = gray
		for _, dep := range depMap[id] {
			switch color[dep] {
			case gray:
				return fmt.Errorf("%s -> %s", id, dep)
			case white:
				if err := dfs(dep); err != nil {
					return fmt.Errorf("%s -> %s", id, dep)
				}
			}
		}
		color[id] = black
		return nil
	}

	for _, p := range programs {
		if color[p.ID] == white {
			if err := dfs(p.ID); err != nil {
				return err
			}
		}
	}
	return nil
}
