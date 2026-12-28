package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"time"

	"github.com/piyush-gambhir/scraping-everything/scrape"
)

// doctor opens a page of its own in each browser and prints the settings. It uses no network.
func doctor(ctx context.Context, args []string) error {
	s, err := settingsOnly("doctor", args, nil)
	if err != nil {
		return err
	}
	fmt.Printf("scrape %s, %s, %s/%s\n\n", version, runtime.Version(), runtime.GOOS, runtime.GOARCH)

	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, `<div id="root"></div><script>document.getElementById('root').textContent = 'The browser works.'</script>`)
	}))
	defer page.Close()
	port := page.Listener.Addr().(*net.TCPAddr).Port
	scraper, err := scrape.New(scrape.Config{
		ChromiumPath: s.ChromiumPath, ChromiumNoSandbox: s.ChromiumNoSandbox, BloodPath: s.BloodPath,
		Worker: s.Worker, AllowPrivateNetworks: true, AllowedPorts: []uint16{uint16(port)},
	})
	if err != nil {
		return err
	}
	defer scraper.Close()

	failed := false
	check := func(engine scrape.Engine, path, missing string) error {
		if path == "" {
			fmt.Printf("%-10s %s\n", engine, missing)
			return nil
		}
		req := scrape.NewRequest(page.URL)
		req.Engine, req.RespectRobots = engine, false
		start := time.Now()
		result, err := scraper.Scrape(ctx, req)
		if err != nil {
			return err
		}
		if !result.OK {
			failed = true
			fmt.Printf("%-10s FAILED: %s (%s)\n", engine, result.Error.Message, path)
			return nil
		}
		fmt.Printf("%-10s works, first page in %d ms (%s)\n", engine, time.Since(start).Milliseconds(), path)
		return nil
	}
	if err := check(scrape.Chromium, s.ChromiumPath, "not found. Pages that need a browser will fail"); err != nil {
		return err
	}
	if err := check(scrape.Blood, s.BloodPath, "off"); err != nil {
		return err
	}

	set := func(on bool, yes, no string) string {
		if on {
			return yes
		}
		return no
	}
	fmt.Printf("%-10s %s\n", "sandbox", set(s.ChromiumNoSandbox, "OFF: Chromium runs without its own protection", "on"))
	fmt.Printf("%-10s %s\n", "networks", set(s.AllowPrivateNetworks, "PRIVATE ADDRESSES ALLOWED", "public addresses only"))
	fmt.Printf("%-10s %s\n", "proxy", set(s.ProxyURL != "", "set, not tested", "none"))
	fmt.Printf("%-10s %s\n", "models", set(s.AnthropicAPIKey != "" || s.OpenAIAPIKey != "" || s.LLMBaseURL != "", "set, not tested", "none. Only extract needs one"))
	if failed {
		return errFailed
	}
	return nil
}
