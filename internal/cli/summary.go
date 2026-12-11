package cli

import (
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/rcmendes/atlas/internal/scan"
)

// stderrIsTerminal keeps the human scan summary off pipes and files, where scripts expect structured logs only.
var stderrIsTerminal = func(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// renderScanSummary writes the per-Repository outcome and the next Enrichment step for a terminal user.
func renderScanSummary(w io.Writer, s scan.Summary) {
	if len(s.Repositories) == 0 {
		return
	}
	fmt.Fprintln(w)
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "Repository\tUnits found\tComponents\tWarnings")
	for _, r := range s.Repositories {
		warnings := strings.Join(r.Warnings, "; ")
		if r.Units == 0 && r.ZeroUnitReason != "" {
			if warnings != "" {
				warnings += "; "
			}
			warnings += "zero Units: " + r.ZeroUnitReason
		}
		if warnings == "" {
			warnings = "-"
		}
		fmt.Fprintf(tw, "%s\t%d\t%d\t%s\n", r.Name, r.Units, r.Components, warnings)
	}
	tw.Flush()
	need := fmt.Sprintf("%d Units lack a Unit profile", s.UnitsMissingProfile)
	if s.UnitsMissingProfile == 1 {
		need = "1 Unit lacks a Unit profile"
	}
	// Setup never enriches on its own: API mode costs money, so it is only suggested when the key is set.
	step := "run /atlas-enrich in your agent"
	if e := s.Enrichment.Effective(); os.Getenv(e.APIKeyEnv) != "" {
		step = "run `atlas enrich run` (API mode, " + e.APIKeyEnv + " is set)"
	}
	fmt.Fprintf(w, "Next step: %s; %s.\n", step, need)
}
