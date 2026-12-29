package main

import (
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/piyush-gambhir/scraping-everything/scrape"
)

// newFlags makes the options of a command.
func newFlags(name, arguments string) *flag.FlagSet {
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	f.Usage = func() {
		fmt.Fprintf(f.Output(), "Usage: scrape %s %s [options]\n\n", name, arguments)
		f.PrintDefaults()
	}
	return f
}

// parse reads options before, between and after the arguments, and returns the arguments.
func parse(f *flag.FlagSet, args []string) ([]string, error) {
	var rest []string
	for {
		if err := f.Parse(args); err != nil {
			if err != flag.ErrHelp {
				err = errFailed // flag has printed it
			}
			return nil, err
		}
		if f.NArg() == 0 {
			return rest, nil
		}
		rest = append(rest, f.Arg(0))
		args = f.Args()[1:]
	}
}

func parseURL(f *flag.FlagSet, args []string) (string, error) {
	rest, err := parse(f, args)
	if err != nil {
		return "", err
	}
	if len(rest) != 1 {
		return "", fmt.Errorf("%s needs one address", f.Name())
	}
	return rest[0], nil
}

// settings are the operator's choices, from the environment and then from the command line.
type settings struct {
	scrape.Config
	listen string
	token  string
}

// environment reads variables and keeps the first problem.
type environment struct{ err error }

func (e *environment) text(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// number reads a whole number that fits in this many bits.
func (e *environment) number(name string, fallback int64, bits int) int64 {
	v := os.Getenv(name)
	if v == "" {
		return fallback
	}
	n, err := strconv.ParseInt(v, 10, bits)
	if err != nil && e.err == nil {
		e.err = fmt.Errorf("%s must be a number", name)
	}
	return n
}

func (e *environment) yes(name string) bool {
	v := os.Getenv(name)
	if v == "" {
		return false
	}
	b, err := strconv.ParseBool(v)
	if err != nil && e.err == nil {
		e.err = fmt.Errorf("%s must be true or false", name)
	}
	return b
}

type ports []uint16

func (p *ports) String() string { return "" }

func (p *ports) Set(s string) error {
	*p = nil
	for part := range strings.SplitSeq(s, ",") {
		n, err := strconv.ParseUint(strings.TrimSpace(part), 10, 16)
		if err != nil || n == 0 {
			return fmt.Errorf("%q is not a port", part)
		}
		*p = append(*p, uint16(n))
	}
	return nil
}

// addSettings adds the operator's options to a command. Secrets have no option, because everyone
// on a machine can see the arguments of a program.
func addSettings(f *flag.FlagSet) (*settings, error) {
	s, e := &settings{}, &environment{}
	self, err := ourselves()
	if err != nil {
		return nil, err
	}
	s.Worker = []string{self, workerCommand}
	s.token = os.Getenv("SCRAPE_TOKEN")
	s.ProxyURL = os.Getenv("SCRAPE_PROXY_URL")
	s.AnthropicAPIKey = os.Getenv("ANTHROPIC_API_KEY")
	s.OpenAIAPIKey = os.Getenv("OPENAI_API_KEY")
	s.LLMAPIKey = os.Getenv("SCRAPE_LLM_API_KEY")

	f.IntVar(&s.Concurrency, "concurrency", int(e.number("SCRAPE_CONCURRENCY", 8, 32)), "how many pages to read at once")
	f.IntVar(&s.Browsers, "browsers", int(e.number("SCRAPE_BROWSERS", 2, 32)), "how many browsers to run at once")
	f.StringVar(&s.BloodPath, "blood-path", os.Getenv("SCRAPE_BLOOD_PATH"), "Blood Browser, which is off unless this is set")
	f.StringVar(&s.ChromiumPath, "chromium-path", e.text("SCRAPE_CHROMIUM_PATH", scrape.FindChromium()), "Chromium or Chrome")
	f.BoolVar(&s.ChromiumNoSandbox, "chromium-no-sandbox", e.yes("SCRAPE_CHROMIUM_NO_SANDBOX"), "turn off Chromium's own protection. Only for containers that cannot support it")
	f.StringVar(&s.ProxyCountry, "proxy-country", os.Getenv("SCRAPE_PROXY_COUNTRY"), "country for the proxy when a request names none")
	f.Int64Var(&s.ProxyMaxBytes, "proxy-max-bytes", e.number("SCRAPE_PROXY_MAX_BYTES", 0, 64), "start no more reads through the proxy after this many bytes. 0 is no limit")
	f.StringVar(&s.UserAgent, "user-agent", e.text("SCRAPE_USER_AGENT", scrape.DefaultUserAgent), "how to introduce ourselves to sites")
	f.BoolVar(&s.AllowPrivateNetworks, "allow-private-networks", e.yes("SCRAPE_ALLOW_PRIVATE_NETWORKS"), "allow this machine and private networks. Only for local development")
	f.Int64Var(&s.CacheBytes, "cache-bytes", e.number("SCRAPE_CACHE_BYTES", 64<<20, 64), "memory for recent pages. 0 turns it off")
	f.StringVar(&s.LLMBaseURL, "llm-base-url", os.Getenv("SCRAPE_LLM_BASE_URL"), "address of an OpenAI-compatible service")
	f.StringVar(&s.LLMModel, "llm-model", os.Getenv("SCRAPE_LLM_MODEL"), "default model for openai and openai_compatible")
	allowed := (*ports)(&s.AllowedPorts)
	f.Var(allowed, "allowed-ports", "ports to allow besides 80 and 443, separated by commas")
	if v := os.Getenv("SCRAPE_ALLOWED_PORTS"); v != "" {
		if err := allowed.Set(v); err != nil {
			return nil, fmt.Errorf("SCRAPE_ALLOWED_PORTS: %w", err)
		}
	}
	return s, e.err
}
