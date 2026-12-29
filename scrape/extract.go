package scrape

import (
	"context"
	"slices"
	"time"

	"github.com/piyush-gambhir/scraping-everything/internal/fault"
	"github.com/piyush-gambhir/scraping-everything/internal/llm"
)

// modelTimeout is what the model gets, on top of the time for the page.
const modelTimeout = 2 * time.Minute

// Providers lists who can run the model.
var Providers = llm.Providers

// Extract reads a page and lets a model fill in a JSON Schema from it. It costs money at the
// provider. As with Scrape, the error is only for requests that make no sense.
func (s *Scraper) Extract(ctx context.Context, req ExtractRequest) (out *ExtractResult, err error) {
	err = s.ExtractFunc(ctx, req, func(r *ExtractResult) { out = r })
	return out, err
}

// ExtractFunc is to Extract what ScrapeFunc is to Scrape.
func (s *Scraper) ExtractFunc(ctx context.Context, req ExtractRequest, use func(*ExtractResult)) error {
	schema, err := req.check()
	if err != nil {
		return err
	}
	r := s.read(ctx, req.Request, how{model: true})
	defer r.deliver()
	use(s.extract(ctx, req, schema, r))
	return nil
}

// extract asks the model about a page that was read.
func (s *Scraper) extract(ctx context.Context, req ExtractRequest, schema *llm.Schema, r *reading) *ExtractResult {
	out := &ExtractResult{Problems: []string{}}
	out.Page = *r.result
	out.Page.Truncated = out.Page.Truncated || r.cut
	if !out.Page.OK {
		out.Error = out.Page.Error
		return out
	}
	if out.Page.Unchanged {
		out.OK = true // the caller has the data too
		return out
	}

	ctx, cancel := context.WithTimeout(ctx, modelTimeout)
	defer cancel()
	defer context.AfterFunc(s.ctx, cancel)()
	answer, err := llm.Extract(ctx, llm.Config{
		AnthropicAPIKey: s.config.AnthropicAPIKey, OpenAIAPIKey: s.config.OpenAIAPIKey,
		BaseURL: s.config.LLMBaseURL, APIKey: s.config.LLMAPIKey, Model: s.config.LLMModel,
	}, llm.Request{Provider: req.Provider, Model: req.Model, Instructions: req.Instructions, Schema: schema, Page: r.model})
	if answer != nil {
		out.Usage = ExtractUsage{
			Provider: answer.Provider, Model: answer.Model,
			InputTokens: answer.InputTokens, OutputTokens: answer.OutputTokens,
		}
	}
	if err != nil {
		out.Error = fault.From(err, fault.ModelFailed)
		return out
	}
	out.OK, out.Data = true, answer.Data
	out.Valid = len(answer.Problems) == 0
	out.Problems = append(out.Problems, answer.Problems...)
	return out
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
