// Command scrape reads web pages: on the command line, as an HTTP API, as an MCP server and as an
// AWS Lambda function.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/piyush-gambhir/scraping-everything/internal/pdf"
	"github.com/piyush-gambhir/scraping-everything/internal/worker"
)

// version is set by the release build.
var version = "dev"

const usage = `Reads web pages safely and returns clean content.

Usage: scrape <command> [options]

  fetch URL      read one page
  extract URL    read one page and fill in a JSON Schema with a model
  map URL        list the addresses of a site
  crawl URL      read the pages of a site
  batch [URL...] read a list of pages, from the command line or from standard input
  serve          start the HTTP API
  mcp            serve an AI assistant over standard input and output
  lambda         serve AWS Lambda
  doctor         check the browsers and the settings
  version        print the version

Run "scrape <command> --help" for the options of a command.
`

var commands = map[string]func(ctx context.Context, args []string) error{
	"fetch": fetch, "extract": extract, "map": mapSite, "crawl": crawl, "batch": batch,
	"serve": serve, "mcp": serveMCP, "lambda": serveLambda, "doctor": doctor,
}

// errFailed ends the program with an error that has already been printed.
var errFailed = errors.New("failed")

// workerCommand makes the program do the work on pages for another copy of itself. It is not for
// people, so the help does not name it.
const workerCommand = "worker"

// prepareCommand is for those who build an image: "scrape prepare-pdf FOLDER". See pdf.Prepared.
const prepareCommand = "prepare-pdf"

func work() int {
	// The limits of the process come first: after protectMemory they cannot be written.
	err := worker.Serve(os.Stdin, os.Stdout, protectMemory)
	if err != nil {
		return 1
	}
	return 0
}

func main() {
	if code, done := runAsInit(); done {
		os.Exit(code)
	}
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Print(usage)
		return 0
	case "version", "--version":
		fmt.Println(version)
		return 0
	}
	if args[0] == workerCommand {
		return work()
	}
	if args[0] == prepareCommand && len(args) == 2 {
		if err := pdf.Prepare(args[1]); err != nil {
			fmt.Fprintln(os.Stderr, "scrape:", err)
			return 1
		}
		return 0
	}
	command, ok := commands[args[0]]
	if !ok {
		fmt.Fprintf(os.Stderr, "scrape: there is no command %q\n\n%s", args[0], usage)
		return 2
	}
	protectMemory()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err := command(ctx, args[1:])
	switch {
	case err == nil, errors.Is(err, flag.ErrHelp):
		return 0
	case !errors.Is(err, errFailed):
		fmt.Fprintln(os.Stderr, "scrape:", err)
	}
	return 1
}
