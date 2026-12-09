package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/apoema/atlas/internal/core"
	"github.com/apoema/atlas/internal/domain"
	"github.com/apoema/atlas/internal/mapwriter"
)

const benchmarkUsage = "usage: atlas benchmark cases [--workspace <dir>]\n       atlas benchmark hide <requirement> --out <dir> [--workspace <dir>]\n       atlas benchmark score --answers <file> [--workspace <dir>]"

// benchmark dispatches `atlas benchmark cases|hide|score`.
func benchmark(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("%s", benchmarkUsage)
	}
	sub, rest, req := args[0], args[1:], ""
	if sub == "hide" {
		if len(rest) == 0 || rest[0] == "" || rest[0][0] == '-' {
			return fmt.Errorf("%s", benchmarkUsage)
		}
		req, rest = rest[0], rest[1:]
	}
	fs := flag.NewFlagSet("benchmark", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	ws := fs.String("workspace", ".", "Workspace folder holding the Map")
	out := fs.String("out", "", "folder for the Map with the Requirement hidden")
	answers := fs.String("answers", "", "JSON file of Discovery answers by Requirement ID")
	if err := fs.Parse(rest); err != nil || fs.NArg() > 0 {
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
	case "hide":
		id, err := domain.RequirementIDFrom(req)
		if err != nil {
			return err
		}
		if *out == "" {
			return fmt.Errorf("%s", benchmarkUsage)
		}
		return mapwriter.Write(*out, m.Repositories, core.HideRequirement(m.Units, id), m.History)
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
