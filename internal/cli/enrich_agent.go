package cli

import (
	"flag"
	"time"

	"github.com/rcmendes/atlas/internal/enrich"
)

// agentFlags are the flags of the Agent mode commands: claim, apply and fail.
type agentFlags struct {
	lease     time.Duration
	token     string
	reason    string
	retryable bool
}

func (a *agentFlags) register(fs *flag.FlagSet) {
	fs.DurationVar(&a.lease, "lease", 0, "claim: how long the Lease lasts before the Unit returns to the queue (default 30m)")
	fs.StringVar(&a.token, "token", "", "apply, fail: the Lease token that atlas enrich claim printed")
	fs.StringVar(&a.reason, "reason", "", "fail: why the Unit was not enriched")
	fs.BoolVar(&a.retryable, "retryable", false, "fail: the failure may pass if tried again (a timeout, a rate limit, a reply that fails the schema)")
}

// fits reports whether the flags given belong to the subcommand sub: each flag is for one command, and
// fail needs both a token and a reason.
func (a agentFlags) fits(sub string) bool {
	switch sub {
	case "claim":
		return a.token == "" && a.reason == "" && !a.retryable
	case "apply":
		return a.lease == 0 && a.reason == "" && !a.retryable
	case "fail":
		return a.lease == 0 && a.token != "" && a.reason != ""
	}
	return a.lease == 0 && a.token == "" && a.reason == "" && !a.retryable
}

func (a agentFlags) options() enrich.AgentOptions {
	return enrich.AgentOptions{Lease: a.lease, Retry: retryPolicy}
}
