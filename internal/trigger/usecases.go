package trigger

import (
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"
)

type useCaseFile struct {
	Name      string `yaml:"name"`
	Agent     string `yaml:"agent"`
	Principal string `yaml:"principal"`
	InfoClass string `yaml:"info_class"`
	Repo      string `yaml:"repo"`
	Summary   string `yaml:"summary"`
	Trigger   *struct {
		Kind   string `yaml:"kind"`
		Source string `yaml:"source"`
		Event  string `yaml:"event"`
		Filter string `yaml:"filter"`
		Cron   string `yaml:"cron"`
	} `yaml:"trigger"`
	LaunchLimit *struct {
		Count  int    `yaml:"count"`
		Window string `yaml:"window"`
	} `yaml:"launch_limit"`
}

// LoadDir saves every use case in dir that declares a trigger.
func LoadDir(engine *Engine, dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".yaml" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return err
		}
		var file useCaseFile
		if err := yaml.Unmarshal(raw, &file); err != nil {
			return err
		}
		if file.Trigger == nil {
			continue
		}
		window := 24 * time.Hour
		limit := 0
		if file.LaunchLimit != nil {
			limit = file.LaunchLimit.Count
			if parsed, err := time.ParseDuration(file.LaunchLimit.Window); err == nil && parsed > 0 {
				window = parsed
			}
		}
		infoClass := file.InfoClass
		if infoClass == "" {
			infoClass = "internal"
		}
		if err := engine.Save(Trigger{
			ID:           file.Name,
			Name:         file.Name,
			Kind:         file.Trigger.Kind,
			Source:       file.Trigger.Source,
			EventType:    file.Trigger.Event,
			CEL:          file.Trigger.Filter,
			Cron:         file.Trigger.Cron,
			AgentID:      file.Agent,
			PrincipalID:  file.Principal,
			LaunchLimit:  limit,
			LaunchWindow: window,
			Enabled:      true,
			Repo:         file.Repo,
			Task:         file.Summary,
			InfoClass:    infoClass,
		}); err != nil {
			return err
		}
	}
	return nil
}
