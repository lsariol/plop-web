// Command plop-web serves Plop's website, or runs one small operator command.
package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/lsariol/blackboxlog"
	"github.com/lsariol/plop-web/internal/site"
)

// command is one entry of the command table; help comes from it.
type command struct {
	name, summary, usage, example string
	run                           func(args []string) int
}

var commands []command

func init() {
	commands = []command{
		{"serve", "Run the server (what the compose file starts)", "plop-web serve", "plop-web serve", runServe},
		{"health", "Exit 0 if the server answers its health check", "plop-web health", "docker exec plop-web /plop-web health", runHealth},
		{"version", "Print the version", "plop-web version", "plop-web version", runVersion},
		{"help", "Show commands, or one command's usage", "plop-web help [command]", "plop-web help serve", runHelp},
	}
}

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		os.Exit(runHelp(nil))
	}
	for _, c := range commands {
		if c.name == args[0] {
			os.Exit(c.run(args[1:]))
		}
	}
	fmt.Fprintf(os.Stderr, "! Unknown command %q. Run \"plop-web help\" to list the commands.\n", args[0])
	os.Exit(1)
}

func runHelp(args []string) int {
	if len(args) > 0 {
		for _, c := range commands {
			if c.name == args[0] {
				fmt.Printf("%s\n\nUsage:\n  %s\n\nExample:\n  %s\n", c.summary, c.usage, c.example)
				return 0
			}
		}
		fmt.Fprintf(os.Stderr, "! Unknown command %q.\nUsage: plop-web help [command]\n", args[0])
		return 1
	}
	fmt.Print("Usage: plop-web <command>\n\nCommands:\n")
	for _, c := range commands {
		fmt.Printf("  %-9s %s\n", c.name, c.summary)
	}
	return 0
}

func runVersion([]string) int {
	fmt.Println(version())
	return 0
}

// runServe runs the server until SIGINT or SIGTERM (docker stop).
func runServe(args []string) int {
	if len(args) > 0 {
		fmt.Fprintln(os.Stderr, "! serve takes no arguments.\nUsage: plop-web serve")
		return 1
	}
	log := blackboxlog.New(blackboxlog.Options{})
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	s, err := site.New(site.NewReleases(repo(), log), log)
	if err != nil {
		log.Error("pages failed to load", "component", "http", "err", fmt.Errorf("templates: %w", err))
		return 1
	}
	srv := &http.Server{
		Addr:              addr(),
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("server started", "component", "http", "addr", srv.Addr)

	select {
	case err := <-errc:
		log.Error("server stopped", "component", "http", "err", fmt.Errorf("http: %w", err))
		return 1
	case <-ctx.Done():
	}
	// Docker kills the container after 10 seconds.
	shutdown, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil {
		log.Error("shutdown failed", "component", "http", "err", fmt.Errorf("http: %w", err))
		return 1
	}
	log.Info("server stopped", "component", "http")
	return 0
}

// runHealth asks the server in this container; the compose healthcheck runs it.
func runHealth([]string) int {
	_, port, err := net.SplitHostPort(addr())
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ health: PLOP_WEB_ADDR must look like :3115: %v\n", err)
		return 1
	}
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://localhost:" + port + "/healthz")
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ health: %v; is \"plop-web serve\" running?\n", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "✗ health: the server answered %s\n", resp.Status)
		return 1
	}
	return 0
}

// addr is the listen address, PLOP_WEB_ADDR or :3115.
func addr() string {
	if a := os.Getenv("PLOP_WEB_ADDR"); a != "" {
		return a
	}
	return ":3115"
}

// repo is the GitHub repository whose Releases hold the desktop app, PLOP_WEB_REPO or lsariol/plop-desktop.
func repo() string {
	if r := os.Getenv("PLOP_WEB_REPO"); r != "" {
		return r
	}
	return "lsariol/plop-desktop"
}

// version is the deployed release, from PLOP_WEB_VERSION.
func version() string {
	if v := os.Getenv("PLOP_WEB_VERSION"); v != "" {
		return v
	}
	return "dev"
}
