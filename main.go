package main

import (
	"flag"
	"fmt"
	"os"

	handler "github.com/edte/jce-lsp/protocol"
	"github.com/tliron/commonlog"
	_ "github.com/tliron/commonlog/simple"
	"github.com/tliron/glsp/server"
)

func main() {
	version := flag.Bool("version", false, "print version and exit")
	flag.BoolVar(version, "v", false, "print version and exit (shorthand)")
	verbose := flag.Int("verbose", 1, "log verbosity level (0=off, 1=info, 2=debug)")
	strict := flag.Bool("strict", false, "enable strict diagnostics (field ID gaps, empty struct warnings)")
	noDiag := flag.Bool("no-diagnostics", false, "disable all diagnostics")
	flag.Parse()

	if *version {
		fmt.Printf("jce-lsp %s\n", handler.ServerVersion)
		os.Exit(0)
	}

	commonlog.Configure(*verbose, nil)

	h := handler.NewHandler()
	h.Strict = *strict
	h.NoDiagnostics = *noDiag
	wrapped := &handler.WrappedHandler{Inner: &h.Protocol, Handler: h}
	s := server.NewServer(wrapped, handler.ServerName, false)
	s.RunStdio()
}
