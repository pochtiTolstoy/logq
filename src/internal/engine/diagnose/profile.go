package diagnose

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"go.yaml.in/yaml/v3"
)

type profile struct {
	Name    string            `yaml:"profile"`
	Sources map[string]string `yaml:"sources"`
	Signals map[string]signal `yaml:"signals"`
	Rules   []rule            `yaml:"rules"`
}

type signal struct {
	Source      string   `yaml:"source"`
	ContainsAll []string `yaml:"contains_all"`
}

type rule struct {
	ID         string   `yaml:"id"`
	Require    []string `yaml:"require"`
	Supporting []string `yaml:"supporting"`
	Stage      string   `yaml:"stage"`
	Summary    string   `yaml:"summary"`
}

func loadProfile(path string) (profile, error) {
	file, err := os.Open(path)
	if err != nil {
		return profile{}, err
	}
	defer file.Close()

	var p profile
	decoder := yaml.NewDecoder(file)
	decoder.KnownFields(true)
	if err := decoder.Decode(&p); err != nil {
		return profile{}, err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err != nil {
			return profile{}, err
		}
		return profile{}, fmt.Errorf("expected exactly one YAML profile")
	}

	if p.Name == "" || len(p.Rules) == 0 {
		return profile{}, fmt.Errorf("profile name and rules are required")
	}
	for name, path := range p.Sources {
		if path == "." || !fs.ValidPath(path) {
			return profile{}, fmt.Errorf("source %q needs a relative file path inside the archive", name)
		}
	}
	for name, s := range p.Signals {
		if _, ok := p.Sources[s.Source]; !ok {
			return profile{}, fmt.Errorf("signal %q uses unknown source %q", name, s.Source)
		}
		if len(s.ContainsAll) == 0 {
			return profile{}, fmt.Errorf("signal %q needs at least one literal", name)
		}
		for _, literal := range s.ContainsAll {
			if literal == "" || strings.ContainsRune(literal, '\n') {
				return profile{}, fmt.Errorf("signal %q needs nonempty single-line literals", name)
			}
		}
	}
	for _, r := range p.Rules {
		if r.ID == "" || r.Stage == "" || r.Summary == "" || len(r.Require) == 0 {
			return profile{}, fmt.Errorf("each rule needs id, stage, summary and require")
		}
		for _, signals := range [][]string{r.Require, r.Supporting} {
			for _, name := range signals {
				if _, ok := p.Signals[name]; !ok {
					return profile{}, fmt.Errorf("rule %q uses unknown signal %q", r.ID, name)
				}
			}
		}
	}
	return p, nil
}
