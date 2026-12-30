// Command gogsp is a standalone Global Shortcuts provider for niri (and any
// compositor exposing org.gnome.Shell.GrabAccelerators). It replaces the
// confirmation dialog, storage and configuration that gnome-control-center or
// Dux Modular Shell provide for xdg-desktop-portal-gnome.
package main

import (
	"fmt"
	"log"
	"os"

	"github.com/egoist/mygo"

	"gogsp/internal/store"
)

type options struct {
	background bool
	quit       bool
	help       bool
}

func parseArgs(args []string) options {
	var o options
	for _, arg := range args {
		switch arg {
		case "--background", "-b":
			o.background = true
		case "--quit", "-q":
			o.quit = true
		case "--help", "-h":
			o.help = true
		}
	}
	return o
}

func usage() {
	fmt.Fprintf(os.Stderr, `gogsp — Global Shortcuts provider for niri

Usage:
  gogsp                start the service and open the configuration window
  gogsp --background   start the service without opening a window
  gogsp --quit         quit a running instance
`)
}

func main() {
	opts := parseArgs(os.Args[1:])
	if opts.help {
		usage()
		return
	}

	mygo.App.SetName("gogsp")
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	if opts.quit {
		return
	}

	path, err := store.DefaultPath()
	if err != nil {
		log.Fatalf("gogsp: %v", err)
	}
	st, err := store.Open(path)
	if err != nil {
		log.Printf("gogsp: ignoring unreadable %s: %v", path, err)
		st = store.New(path)
	}
	a := newApp(st)

	mygo.App.OnSecondInstance(func(args []string, _ string) {
		o := parseArgs(args)
		if o.quit {
			mygo.App.Quit()
			return
		}
		if !o.background {
			a.showConfigWindow()
		}
	})
	mygo.App.OnWindowAllClosed(func() {
		// Keep running in the background so the provider stays on the bus.
	})
	mygo.App.OnQuit(func() { a.close() })
	mygo.App.WhenReady(func() {
		if err := a.startService(); err != nil {
			log.Printf("gogsp: %v", err)
			mygo.App.Quit()
			return
		}
		if !opts.background {
			a.showConfigWindow()
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
