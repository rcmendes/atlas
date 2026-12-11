package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/rcmendes/atlas/internal/core"
	"github.com/rcmendes/atlas/internal/domain"
	"github.com/rcmendes/atlas/internal/mapwriter"
)

const benchmarkUsage = "usage: atlas benchmark cases [--workspace <dir>]\n" +
	"       atlas benchmark sample [--n <count>] [--workspace <dir>]\n" +
	"       atlas benchmark hide <id> [<id>...] [--prefix <id-prefix>]... --out <dir> [--workspace <dir>]\n" +
	"       atlas benchmark score --answers <file> [--workspace <dir>]"

// benchmark dispatches `atlas benchmark cases|sample|hide|score`. `cases` prints the ground truth, so it is
// operator-side; `sample` is the agent-safe path that lists case IDs without it.
func benchmark(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("%s", benchmarkUsage)
	}
	sub, rest := args[0], args[1:]
	ids := []string{}
	if sub == "hide" {
		// Requirement IDs come first; flags follow (flag stops at the first non-flag argument).
		for len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
			ids = append(ids, rest[0])
			rest = rest[1:]
		}
	}
	fs := newFlagSet("benchmark")
	ws := fs.String("workspace", ".", "Workspace folder holding the Map")
	out := fs.String("out", "", "folder for the Map with the Requirements hidden")
	answers := fs.String("answers", "", "JSON file of Discovery answers by Requirement ID")
	n := fs.Int("n", 0, "how many cases `sample` picks (0 or more than the case count picks all)")
	var prefixes []string
	fs.Func("prefix", "also hide every Requirement ID starting with this prefix (repeatable)", func(s string) error {
		if s == "" || strings.ContainsAny(s, " \t\n") {
			return fmt.Errorf("invalid prefix %q", s)
		}
		prefixes = append(prefixes, s)
		return nil
	})
	if err := parseArgs(fs, rest); err != nil {
		var help helpError
		if errors.As(err, &help) {
			return err
		}
		return fmt.Errorf("%s", benchmarkUsage)
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("%s", benchmarkUsage)
	}
	wsAbs, _ := filepath.Abs(*ws)
	m, ok := mapwriter.Read(wsAbs)
	if !ok {
		return errNoMap
	}
	if m.History == nil {
		return fmt.Errorf("no Requirement history in the Map: set requirements.pattern in workspace.yaml and run atlas scan")
	}
	cases := core.BuildBenchmarkCases(m.Units)
	switch sub {
	case "cases":
		return encode(stdout, cases)
	case "sample":
		picked := []string{}
		for _, c := range core.SampleBenchmarkCases(cases, *n) {
			picked = append(picked, string(c.ID))
		}
		return encode(stdout, picked)
	case "hide":
		if *out == "" || (len(ids) == 0 && len(prefixes) == 0) {
			return fmt.Errorf("%s", benchmarkUsage)
		}
		exact := map[domain.RequirementID]bool{}
		for _, s := range ids {
			id, err := domain.RequirementIDFrom(s)
			if err != nil {
				return err
			}
			exact[id] = true
		}
		hidden := func(id domain.RequirementID) bool {
			if exact[id] {
				return true
			}
			for _, p := range prefixes {
				if strings.HasPrefix(string(id), p) {
					return true
				}
			}
			return false
		}
		return mapwriter.Write(*out, m.Repositories, core.HideRequirements(m.Units, hidden), m.History)
	case "score":
		if *answers == "" {
			return fmt.Errorf("%s", benchmarkUsage)
		}
		raw, err := os.ReadFile(*answers)
		if err != nil {
			return err
		}
		var by map[domain.RequirementID]core.DiscoveryAnswer
		if err := json.Unmarshal(raw, &by); err != nil {
			return fmt.Errorf("invalid answers JSON: %w", err)
		}
		scores := []core.CaseScore{}
		for _, c := range cases {
			a, ok := by[c.ID]
			if !ok {
				continue
			}
			delete(by, c.ID)
			scores = append(scores, core.ScoreDiscovery(c, a))
		}
		for id := range by {
			return fmt.Errorf("answer for %s: not a Requirement in the Map's history", id)
		}
		return encode(stdout, scores)
	}
	return fmt.Errorf("%s", benchmarkUsage)
}

func encode(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
