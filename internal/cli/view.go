package cli

import (
	"context"
	"flag"
	"io"
	"os"
	"os/signal"

	"github.com/rcmendes/atlas/internal/adapters/mapview"
)

// openBrowser is replaced in tests so they never launch a browser.
var openBrowser = mapview.OpenBrowser

// view serves the read-only Map view of the Map home until interrupted (ADR-0009).
func view(args []string, stdout io.Writer) error {
	var port int
	var noOpen bool
	fs, ws, err := parseFlags("view", args, func(fs *flag.FlagSet) {
		fs.IntVar(&port, "port", 0, "port on 127.0.0.1 (default: a free one)")
		fs.BoolVar(&noOpen, "no-open", false, "do not open the browser")
	})
	if err != nil || fs.NArg() > 0 || port < 0 || port > 65535 {
		return orUsage(err)
	}
	if _, err := os.Stat(ws + "/map.json"); err != nil {
		return errNoMap
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	o := mapview.Options{Dir: ws, Port: port}
	if !noOpen {
		o.Open = openBrowser
	}
	return mapview.Serve(ctx, o, stdout)
}
