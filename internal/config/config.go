package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/apoema/atlas/internal/domain"
)

type Workspace struct {
	Repositories []domain.RepositoryName
}

// Load reads and validates <dir>/workspace.yaml; errors are user-readable.
func Load(dir string) (Workspace, error) {
	file := filepath.Join(dir, "workspace.yaml")
	raw, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return Workspace{}, fmt.Errorf("workspace.yaml not found in %s", dir)
	} else if err != nil {
		return Workspace{}, err
	}
	var doc struct {
		Repositories []string `yaml:"repositories"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return Workspace{}, fmt.Errorf("invalid workspace.yaml: %w", err)
	}
	if len(doc.Repositories) == 0 {
		return Workspace{}, errors.New("invalid workspace.yaml: repositories: list at least one remote URL")
	}
	var w Workspace
	for i, u := range doc.Repositories {
		n, err := domain.RepositoryNameOfRemote(u)
		if err != nil {
			return Workspace{}, fmt.Errorf("invalid workspace.yaml: repositories[%d]: %s", i, strings.TrimPrefix(err.Error(), "invalid remote URL "))
		}
		w.Repositories = append(w.Repositories, n)
	}
	return w, nil
}
