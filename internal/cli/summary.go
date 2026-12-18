package cli

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/rcmendes/atlas/internal/scan"
)

// stderrIsTerminal keeps the human scan summary off pipes and files, where scripts expect structured logs only.
var stderrIsTerminal = isCharDevice

// stdoutIsTerminal tells whether stdout is a live terminal; a variable so tests can stand in for one.
var stdoutIsTerminal = isCharDevice

// isCharDevice reports whether w is a terminal file.
func isCharDevice(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// renderScanSummary writes the per-Repository outcome and the next Enrichment step for a terminal user.
func renderScanSummary(w io.Writer, s scan.Summary) {
	// Strays are named even when no Repository was scanned, since a typo in a profile is their usual cause.
	defer renderStrays(w, s.Strays)
	if len(s.Repositories) == 0 {
		return
	}
	fmt.Fprintln(w)
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	// The messaging counts get columns only when some Repository has any, so other scans print the table they always did.
	messaging := false
	for _, r := range s.Repositories {
		messaging = messaging || r.MessageTypes > 0 || r.UnresolvedMessageUses > 0
	}
	header := "Repository\tUnits found\tComponents\t"
	if messaging {
		header += "Message types\tUnresolved uses\t"
	}
	fmt.Fprintln(tw, header+"Warnings")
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
		counts := ""
		if messaging {
			counts = fmt.Sprintf("%d\t%d\t", r.MessageTypes, r.UnresolvedMessageUses)
		}
		fmt.Fprintf(tw, "%s\t%d\t%d\t%s%s\n", r.Name, r.Units, r.Components, counts, warnings)
	}
	tw.Flush()
	if s.Retries > 0 {
		var by []string
		for _, r := range s.Repositories {
			if r.Retries > 0 {
				by = append(by, fmt.Sprintf("%s %d", r.Name, r.Retries))
			}
		}
		fmt.Fprintf(w, "Retries: %d (%s).\n", s.Retries, strings.Join(by, ", "))
	}
	var kinds []string
	for k, n := range s.EntryPoints {
		kinds = append(kinds, fmt.Sprintf("%d %s", n, k))
	}
	sort.Strings(kinds)
	if len(kinds) > 0 {
		fmt.Fprintf(w, "Entry points: %s.\n", strings.Join(kinds, ", "))
	}
	var joins []string
	for k, n := range s.PublishesConsumes {
		joins = append(joins, fmt.Sprintf("%d joined on %s", n, k))
	}
	sort.Strings(joins)
	if len(joins) > 0 {
		fmt.Fprintf(w, "Publishes / Consumes: %s.\n", strings.Join(joins, ", "))
	}
	if s.ConfigConfirmed > 0 || s.ConfigMismatches > 0 {
		fmt.Fprintf(w, "Configuration: %d confirmed, %d mismatched.\n", s.ConfigConfirmed, s.ConfigMismatches)
	}
	need := fmt.Sprintf("%d Units lack a Unit profile", s.UnitsMissingProfile)
	if s.UnitsMissingProfile == 1 {
		need = "1 Unit lacks a Unit profile"
	}
	// Setup never enriches on its own: API mode costs money, so it is only suggested when the key is set.
	step := "run /atlas-enrich in your agent"
	if e := s.Enrichment.Effective(); os.Getenv(e.APIKeyEnv) != "" {
		step = "run `atlas enrich` (API mode, " + e.APIKeyEnv + " is set)"
	}
	fmt.Fprintf(w, "Next step: %s; %s.\n", step, need)
}

// renderStrays names each clone in the scan root that the scan skipped, and why.
func renderStrays(w io.Writer, strays []scan.Stray) {
	if len(strays) == 0 {
		return
	}
	fmt.Fprintf(w, "Skipped clones: %d not mapped.\n", len(strays))
	for _, s := range strays {
		origin := s.Origin
		if origin == "" {
			origin = "no origin remote"
		}
		why := "unlisted in every Workspace profile"
		switch {
		case s.DuplicateOf != "":
			why = "duplicate clone of Core Repository " + string(s.DuplicateOf) + ", mapped from another folder"
		case s.Excluded != nil:
			why = "falls under " + s.Excluded.String()
		}
		fmt.Fprintf(w, "  %s (%s): %s\n", s.Folder, origin, why)
	}
}
