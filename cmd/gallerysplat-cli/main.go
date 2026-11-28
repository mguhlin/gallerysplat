package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"gallerysplat/internal/library"
	"os"
	"os/signal"
	"time"
)

func main() {
	dir := flag.String("data", "data", "managed library")
	source := flag.String("import", "", "recursively import a read-only source")
	verify := flag.Bool("verify", false, "verify SHA-256 of every managed file")
	faces := flag.Bool("faces", false, "find/resume local face groups without assigning names")
	setup := flag.Bool("setup-faces", false, "download optional local face tools")
	flag.Parse()
	l, e := library.Open(*dir)
	if e != nil {
		fail(e)
	}
	defer l.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if *setup {
		if e = library.SetupFaceTools(ctx, func(p library.Progress) { _ = json.NewEncoder(os.Stdout).Encode(p) }); e != nil {
			fail(e)
		}
	}
	if *faces {
		if e = l.AnalyzeFaces(ctx, func(p library.Progress) { _ = json.NewEncoder(os.Stdout).Encode(p) }); e != nil {
			fail(e)
		}
	}
	if *source != "" {
		last := time.Time{}
		_, e = l.Import(ctx, *source, func(p library.Progress) {
			if !p.Running || time.Since(last) > 3*time.Second {
				_ = json.NewEncoder(os.Stdout).Encode(p)
				last = time.Now()
			}
		})
		if e != nil {
			fail(e)
		}
	}
	if *verify {
		if e = l.Verify(ctx); e != nil {
			fail(e)
		}
		fmt.Println("All managed files verified")
	}
	s, e := l.Stats()
	if e != nil {
		fail(e)
	}
	_ = json.NewEncoder(os.Stdout).Encode(s)
}
func fail(e error) { fmt.Fprintln(os.Stderr, e); os.Exit(1) }
