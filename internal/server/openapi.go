package server

import (
	"encoding/json"
	"sync"

	"github.com/google/jsonschema-go/jsonschema"

	"github.com/piyush-gambhir/scraping-everything/internal/schema"
	"github.com/piyush-gambhir/scraping-everything/scrape"
)

type object = map[string]any

// endpoint describes one route of the API.
type endpoint struct {
	path, id, summary string
	request           *jsonschema.Schema
	// lines are the kinds of line in a stream. A plain answer has one entry and stream is false.
	lines  []string
	stream bool
}

func endpoints() []endpoint {
	extract := schema.WithDefaults(scrape.NewExtractRequest("", nil))
	extract.Properties["schema"].Types, extract.Properties["schema"].Type = []string{"object", "boolean"}, ""
	extract.Properties["provider"].Enum = []any{"anthropic", "openai", "openai_compatible"}
	extract.Properties["provider"].Default = json.RawMessage(`"anthropic"`)
	return []endpoint{
		{"/v1/scrape", "scrape", "Read one page", schema.WithDefaults(scrape.NewRequest("")), []string{"Result"}, false},
		{"/v1/extract", "extract", "Read one page and fill in a JSON Schema with a model", extract, []string{"ExtractResult"}, false},
		{"/v1/map", "map", "List the addresses of a site", schema.WithDefaults(scrape.NewMapRequest("")), []string{"MapResult"}, false},
		{"/v1/crawl", "crawl", "Follow the links of a site. One JSON value per line, then a summary", schema.WithDefaults(scrape.NewCrawlRequest("")), []string{"CrawlResult", "SummaryLine"}, true},
		{"/v1/batch", "batch", "Read a list of pages. One JSON value per line, in the order they finish", schema.WithDefaults(scrape.BatchRequest{Options: scrape.DefaultOptions()}), []string{"BatchResult"}, true},
	}
}

func ref(name string) object { return object{"$ref": "#/components/schemas/" + name} }

func content(media string, s any) object { return object{media: object{"schema": s}} }

// OpenAPI describes the API. It is made from the Go types, so it cannot say something else.
var OpenAPI = sync.OnceValue(func() []byte {
	refusal := func(description string) object {
		return object{"description": description, "content": content("application/json", object{
			"type": "object", "required": []string{"error"}, "properties": object{"error": ref("Refusal")},
		})}
	}
	busy := refusal("Too much work at the moment")
	busy["headers"] = object{"Retry-After": object{"schema": object{"type": "integer"}, "description": "Seconds to wait"}}

	paths := object{}
	for _, e := range endpoints() {
		media, answer := "application/json", any(ref(e.lines[0]))
		if e.stream {
			media = "application/x-ndjson"
			if len(e.lines) > 1 {
				kinds := []object{}
				for _, name := range e.lines {
					kinds = append(kinds, ref(name))
				}
				answer = object{"oneOf": kinds}
			}
		}
		paths[e.path] = object{"post": object{
			"operationId": e.id,
			"summary":     e.summary,
			"security":    []object{{}, {"token": []string{}}},
			"requestBody": object{"required": true, "content": content("application/json", e.request)},
			"responses": object{
				"200": object{"description": "The request was carried out. A page that could not be read has ok: false", "content": content(media, answer)},
				"400": refusal("The request is wrong"),
				"401": refusal("No token, or the wrong one"),
				"429": busy,
			},
		}}
	}
	for path, what := range map[string][2]string{
		"/healthz":      {"The program runs", "text/plain"},
		"/readyz":       {"It can take more work", "text/plain"},
		"/metrics":      {"Counters for Prometheus", "text/plain"},
		"/openapi.json": {"This description", "application/json"},
	} {
		responses := object{"200": object{"description": what[0], "content": content(what[1], object{})}}
		if path == "/readyz" {
			responses["503"] = object{"description": "Busy, or shutting down"}
		}
		if path == "/metrics" {
			responses["401"] = refusal("No token, or the wrong one")
		}
		paths[path] = object{"get": object{"operationId": path[1:], "summary": what[0], "responses": responses}}
	}

	out, err := json.MarshalIndent(object{
		"openapi": "3.1.0",
		"info": object{
			"title": "Scraping Everything", "version": "1",
			"description": "Reads web pages safely and returns clean content.",
			"license":     object{"name": "MIT", "identifier": "MIT"},
		},
		"servers": []object{{"url": "http://127.0.0.1:8080"}},
		"paths":   paths,
		"components": object{
			"securitySchemes": object{"token": object{"type": "http", "scheme": "bearer", "description": "SCRAPE_TOKEN, if the server has one"}},
			"schemas": object{
				"Result":        schema.For[scrape.Result](),
				"ExtractResult": schema.For[scrape.ExtractResult](),
				"MapResult":     schema.For[scrape.MapResult](),
				"CrawlResult":   schema.For[scrape.CrawlResult](),
				"BatchResult":   schema.For[scrape.BatchResult](),
				"SummaryLine":   schema.For[SummaryLine](),
				"Refusal":       schema.For[Refusal](),
			},
		},
	}, "", "  ")
	if err != nil {
		panic(err)
	}
	return append(out, '\n')
})
