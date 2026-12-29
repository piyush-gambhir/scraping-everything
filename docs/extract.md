# Get JSON by schema

Describe the fields you want with a JSON Schema, and a model fills them in.

This is the only part that uses a model. Set the key of one provider before you start the server:

| Provider | `provider` | Environment variable |
| --- | --- | --- |
| Anthropic (default) | `anthropic` | `ANTHROPIC_API_KEY` |
| OpenAI | `openai` | `OPENAI_API_KEY` |
| A service that speaks the OpenAI API | `openai_compatible` | `SCRAPE_LLM_BASE_URL`, `SCRAPE_LLM_API_KEY` |

## Send a schema

```bash
curl http://127.0.0.1:8080/v1/extract \
  -H "Content-Type: application/json" \
  -d '{
    "url": "https://www.iana.org/help/example-domains",
    "schema": {
      "type": "object",
      "properties": {
        "title": { "type": "string", "description": "Main heading" },
        "link": { "type": "string", "description": "Address of the first link" }
      },
      "required": ["title"]
    }
  }'
```

`schema` is a [JSON Schema](https://json-schema.org/learn/getting-started-step-by-step). A `description` on a field tells the model what to look for.

## Read the answer

| Field | Meaning |
| --- | --- |
| `ok` | Whether the page was read and the model answered. If not, see `error` |
| `valid` | Whether the answer matches your schema |
| `data` | The filled-in fields, or `null` if the answer does not match |
| `problems` | What does not match |
| `page` | The page, as [scrape](scrape.md) returns it |
| `usage` | The provider, the model and how many tokens it used |
| `error` | Why there is no answer, with a [code](results.md) |

Check `valid` before you use `data`.

To pay only when a page has changed, send its last `page.content_hash` as [`if_hash`](results.md#see-if-a-page-changed). If it is the same, `ok` and `page.unchanged` are `true`, `data` is `null`, and the model is not asked. A page that came only in part has no hash, so the model is asked: add `expect` to say what must be there.

## Options

You can send every [scrape option](scrape.md), and these:

| Field | Meaning |
| --- | --- |
| `schema` | Required. The JSON Schema to fill in |
| `expect` | [What must be on the page](scrape.md#say-what-must-be-there). If it is not, the model is not asked and nothing is charged. The same goes for a page that is probably the wrong one |
| `main_content` | Default `false`, unlike in scrape |
| `instructions` | Extra guidance for the model |
| `provider` | One of the three above |
| `model` | The model to use |

For Anthropic, the default model is `claude-haiku-5-5`. For the other two, name a model in the request or in `SCRAPE_LLM_MODEL`.

## What the model can do

Anyone can write anything on a web page, including instructions for a model. So the page is passed as data, the model gets no tools, and its answer is checked against your schema. A page can still contain false information. Check values that matter.

The model gets the whole page with its menus and footers, because phone numbers, addresses and opening hours are often there. Send `"main_content": true` to leave them out, which costs less. Text that visitors do not see is left out as far as we can tell. That [filter](limits.md#things-to-know) makes hidden instructions harder to place, but it is no guarantee, and it does not stop instructions in plain sight.

The model also sees the data that the page publishes for search engines, because prices and dates are often there. A very long page is cut before it is sent.

Each call costs money at your provider. The [TypeScript client](typescript.md) never repeats one by itself.
