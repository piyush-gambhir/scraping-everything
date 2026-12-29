package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/lambda"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/piyush-gambhir/scraping-everything/internal/mcp"
	"github.com/piyush-gambhir/scraping-everything/internal/server"
	"github.com/piyush-gambhir/scraping-everything/scrape"
)

// drainTime is how long running requests may take to finish after a stop signal.
const drainTime = 20 * time.Second

// settingsOnly parses a command that has only the operator's options.
func settingsOnly(name string, args []string, more func(*flag.FlagSet, *settings)) (*settings, error) {
	f := newFlags(name, "")
	s, err := addSettings(f)
	if err != nil {
		return nil, err
	}
	if more != nil {
		more(f, s)
	}
	rest, err := parse(f, args)
	if err == nil && len(rest) > 0 {
		err = fmt.Errorf("%s takes no arguments", name)
	}
	return s, err
}

func serve(ctx context.Context, args []string) error {
	s, err := settingsOnly("serve", args, func(f *flag.FlagSet, s *settings) {
		listen := os.Getenv("SCRAPE_LISTEN")
		if listen == "" {
			listen = "127.0.0.1:8080"
		}
		f.StringVar(&s.listen, "listen", listen, "address and port. Any address other than loopback needs SCRAPE_TOKEN")
	})
	if err != nil {
		return err
	}
	if err := checkListen(s); err != nil {
		return err
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	scraper, err := scrape.New(s.Config)
	if err != nil {
		return err
	}
	defer scraper.Close()

	api := server.New(scraper, s.token, 4*max(1, s.Concurrency))
	listener, err := net.Listen("tcp", s.listen)
	if err != nil {
		return err
	}
	h := &http.Server{Handler: api.Handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 64 << 10}
	slog.Info("listening", "address", listener.Addr().String(), "chromium", s.ChromiumPath != "", "blood", s.BloodPath != "", "proxy", s.ProxyURL != "")
	if s.UserAgent == scrape.DefaultUserAgent {
		slog.Warn("SCRAPE_USER_AGENT is not set, so sites cannot tell who runs this reader. docs/reader-page.md has a page to publish and link to")
	}

	stopped := make(chan error, 1)
	go func() {
		<-ctx.Done()
		api.Drain()
		drain, cancel := context.WithTimeout(context.Background(), drainTime)
		defer cancel()
		err := h.Shutdown(drain)
		if errors.Is(err, context.DeadlineExceeded) {
			err = h.Close()
		}
		stopped <- err
	}()
	if err := h.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return <-stopped
}

func checkListen(s *settings) error {
	host, _, err := net.SplitHostPort(s.listen)
	if err != nil {
		return errors.New("listen must be an address and a port, such as 127.0.0.1:8080")
	}
	addr, err := netip.ParseAddr(host)
	local := strings.EqualFold(host, "localhost") || err == nil && addr.Unmap().IsLoopback()
	switch {
	case local:
		return nil
	case s.token == "":
		return errors.New("SCRAPE_TOKEN must be set to listen on " + s.listen)
	case s.AllowPrivateNetworks:
		return errors.New("private networks cannot be allowed when other machines can reach the server")
	}
	return nil
}

func serveLambda(_ context.Context, args []string) error {
	s, err := settingsOnly("lambda", args, nil)
	if err != nil {
		return err
	}
	if s.AllowPrivateNetworks {
		return errors.New("private networks cannot be allowed on Lambda")
	}
	if os.Getenv("AWS_LAMBDA_RUNTIME_API") == "" {
		return errors.New("this command only works inside AWS Lambda")
	}
	scraper, err := scrape.New(s.Config)
	if err != nil {
		return err
	}
	defer scraper.Close()
	api := server.New(scraper, "", 4*max(1, s.Concurrency))
	lambda.Start(func(ctx context.Context, event server.Invocation) (json.RawMessage, error) {
		return api.Invoke(ctx, event)
	})
	return nil
}

func serveMCP(ctx context.Context, args []string) error {
	s, err := settingsOnly("mcp", args, nil)
	if err != nil {
		return err
	}
	scraper, err := scrape.New(s.Config)
	if err != nil {
		return err
	}
	defer scraper.Close()
	err = mcp.New(scraper, version, s.Provider()).Run(ctx, &sdk.StdioTransport{})
	if ctx.Err() != nil {
		return nil
	}
	return err
}
