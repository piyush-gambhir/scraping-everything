import { site } from "@/lib/site";

/** The commands from the quickstart guide. */
export const INSTALL = `git clone ${site.repository}.git && cd scraping-everything/apps/api && cp .env.example .env`;

export const REQUEST = `curl http://localhost:8000/api/v1/platform/extract \\
  -H "Content-Type: application/json" \\
  -d '{
    "urls": ["https://example.com"],
    "schema": {
      "name": "page",
      "description": "A simple web page",
      "fields": [
        { "name": "title", "type": "string", "description": "Main heading" },
        {
          "name": "link",
          "type": "url",
          "description": "First link",
          "required": false
        }
      ]
    }
  }'`;

export const RESPONSE = `{
  "url": "https://example.com",
  "status": "completed",
  "data": {
    "title": "Example Domain",
    "link": "https://www.iana.org/domains/example"
  },
  "provider_used": "openai",
  "tokens_used": 412,
  "cost_estimate": 0.0001,
  "validation_errors": []
}`;
