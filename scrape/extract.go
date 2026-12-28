package scrape

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/llm"
)

// modelTimeout is what the model gets, on top of the time for the page.
const modelTimeout = 2 * time.Minute

// maxStructuredData is how much of a page's structured data the model sees.
const maxStructuredData = 50_000

// Providers lists who can run the model.
var Providers = llm.Providers

// Extract reads a page and lets a model fill in a JSON Schema from it. It costs money at the
// provider. As with Scrape, the error is only for requests that make no sense.
func (s *Scraper) Extract(ctx context.Context, req ExtractRequest) (*ExtractResult, error) {
	schema, err := req.check()
	if err != nil {
		return nil, err
	}
	out := &ExtractResult{Problems: []string{}}
	var text string
	s.read(ctx, req.Request, false, func(r *reading) {
		out.Page = *r.result
		if r.result.OK {
			text = r.doc.forModel(req.MainContent)
			if len(text) > llm.MaxPage {
				text = strings.ToValidUTF8(text[:llm.MaxPage], "")
				out.Page.Truncated = true
			}
		}
	})
	if !out.Page.OK {
		out.Error = out.Page.Error
		return out, nil
	}

	ctx, cancel := context.WithTimeout(ctx, modelTimeout)
	defer cancel()
	defer context.AfterFunc(s.ctx, cancel)()
	answer, err := llm.Extract(ctx, llm.Config{
		AnthropicAPIKey: s.config.AnthropicAPIKey, OpenAIAPIKey: s.config.OpenAIAPIKey,
		BaseURL: s.config.LLMBaseURL, APIKey: s.config.LLMAPIKey, Model: s.config.LLMModel,
	}, llm.Request{Provider: req.Provider, Model: req.Model, Instructions: req.Instructions, Schema: schema, Page: text})
	if answer != nil {
		out.Usage = ExtractUsage{
			Provider: answer.Provider, Model: answer.Model,
			InputTokens: answer.InputTokens, OutputTokens: answer.OutputTokens,
		}
	}
	if err != nil {
		out.Error = fault.From(err, fault.ModelFailed)
		return out, nil
	}
	out.OK, out.Data = true, answer.Data
	out.Valid = len(answer.Problems) == 0
	out.Problems = append(out.Problems, answer.Problems...)
	return out, nil
}

// Validate checks an extraction without reading anything.
func (r ExtractRequest) Validate() error {
	_, err := r.check()
	return err
}

func (r ExtractRequest) check() (*llm.Schema, error) {
	if err := r.Request.Validate(); err != nil {
		return nil, err
	}
	if r.Schema == nil {
		return nil, bad("schema is missing")
	}
	if r.Provider != "" && !slices.Contains(llm.Providers, r.Provider) {
		return nil, bad("provider must be anthropic, openai or openai_compatible")
	}
	schema, err := llm.ParseSchema(r.Schema)
	if err != nil {
		return nil, bad("schema: %v", err)
	}
	return schema, nil
}

// forModel writes the page for a model: what a reader sees, and the data behind it, where prices
// and opening hours often are.
func (d *document) forModel(mainContent bool) string {
	if d.page == nil {
		return d.source
	}
	var b strings.Builder
	b.WriteString("Address: " + d.url.String() + "\n")
	m := d.page.Metadata()
	b.WriteString("Title: " + m.Title + "\n")
	if m.Description != "" {
		b.WriteString("Description: " + m.Description + "\n")
	}
	content, err := d.page.Content(mainContent).Markdown()
	if err != nil {
		content = d.shape.Text
	}
	b.WriteString("\n" + content + "\n")
	if data := d.page.StructuredData(); len(data) > 0 {
		if raw, err := json.Marshal(data); err == nil && len(raw) <= maxStructuredData {
			b.WriteString("\nStructured data:\n" + string(raw) + "\n")
		}
	}
	return b.String()
}
