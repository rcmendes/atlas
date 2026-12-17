package scan

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/rcmendes/atlas/internal/ports"
)

// withExtractorSettings checks the extractors section of workspace.yaml against xs and returns xs with each
// named Extractor configured. A name no Extractor has, or a key its Extractor does not declare, is an error,
// so a typo cannot silently drop facts.
func withExtractorSettings(xs []ports.Extractor, settings map[string]map[string]any) ([]ports.Extractor, error) {
	if len(settings) == 0 {
		return xs, nil
	}
	names := make([]string, 0, len(settings))
	for name := range settings {
		names = append(names, name)
	}
	sort.Strings(names)
	out := slices.Clone(xs)
	for _, name := range names {
		i := slices.IndexFunc(out, func(x ports.Extractor) bool { return x.Name() == name })
		if i < 0 {
			return nil, fmt.Errorf("invalid workspace.yaml: extractors.%s: no Extractor has that name", name)
		}
		var accepted []string
		cx, configurable := out[i].(ports.ConfigurableExtractor)
		if configurable {
			accepted = cx.SettingKeys()
		}
		keys := make([]string, 0, len(settings[name]))
		for key := range settings[name] {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if !slices.Contains(accepted, key) {
				return nil, fmt.Errorf("invalid workspace.yaml: extractors.%s.%s: Extractor %s does not accept that key (it accepts: %s)",
					name, key, name, acceptedList(accepted))
			}
		}
		if configurable {
			out[i] = cx.WithSettings(settings[name])
		}
	}
	return out, nil
}

func acceptedList(keys []string) string {
	if len(keys) == 0 {
		return "none"
	}
	return strings.Join(keys, ", ")
}
