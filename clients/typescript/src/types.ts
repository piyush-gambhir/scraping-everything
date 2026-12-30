/** The wire format of the engine, field for field. docs/design.md is the contract. */

export type Engine = "http" | "blood" | "chromium";

export type ErrorCode =
  | "invalid_url"
  | "address_not_allowed"
  | "robots_disallowed"
  | "robots_unavailable"
  | "dns_failed"
  | "connect_failed"
  | "tls_failed"
  | "timeout"
  | "too_large"
  | "too_many_redirects"
  | "http_error"
  | "blocked"
  | "captcha"
  | "login_required"
  | "rate_limited"
  | "empty_page"
  | "not_found_page"
  | "incomplete"
  | "unsupported_content"
  | "browser_unavailable"
  | "browser_failed"
  | "proxy_unavailable"
  | "proxy_failed"
  | "cancelled"
  | "model_unavailable"
  | "model_failed"
  | "internal";

/** Everything a read can return, by the name used in `formats`. */
export interface FormatContent {
  markdown: string;
  text: string;
  html: string;
  raw_html: string;
  links: Link[];
  images: Image[];
  metadata: Metadata;
  structured_data: unknown[];
  forms: Form[];
  tables: Table[];
  details: Details;
  /** PNG in base64. */
  screenshot: string;
}

export type Format = keyof FormatContent;
export type DefaultFormats = readonly ["markdown", "metadata"];

/** How to read a page. Shared by scrape, extract, crawl and batch. */
export interface ReadOptions<F extends readonly Format[] = readonly Format[]> {
  /** Default `["markdown", "metadata"]`. */
  formats?: F;
  /** Leave out menus, footers and cookie notices. Default `true`, and `false` for extract. */
  main_content?: boolean;
  /**
   * Read the pages in frames as parts of the page. Default `true`. With `false`, nothing in a frame counts, such as a booking
   * form of another company. `raw_html` keeps what the page itself holds of it.
   */
  frames?: boolean;
  /**
   * With `render: "auto"`, also open a browser for a page that can be read but has empty places that a script probably fills.
   * Default `true`. `false` costs less.
   */
  fill_gaps?: boolean;
  /** Names and CSS selectors. Returns the matching texts. */
  selectors?: Record<string, string>;
  /**
   * What must be on the page: texts that a visitor sees, and CSS selectors that match an element with visible content. If a plain read
   * lacks one, a browser is opened. If it is still missing, the error is `incomplete`.
   */
  expect?: { contains?: readonly string[]; selectors?: readonly string[] };
  render?: "auto" | "never" | "always";
  /** Naming one turns the fallback off. */
  engine?: "auto" | Engine;
  proxy?: "auto" | "never" | "always";
  /** Two-letter code. Needs a proxy. */
  country?: string;
  /** CSS selector to wait for in a browser. */
  wait_for?: string;
  /** Scroll to the end to load more. */
  scroll?: boolean;
  /** Extra headers for the page's own origin. If-None-Match and If-Modified-Since are refused. Use etag and last_modified on scrape and extract only. */
  headers?: Record<string, string>;
  /** Default `true`. Turn off only for sites you own. */
  respect_robots?: boolean;
  /** For the whole read: 1000 to 120000. Default 30000. */
  timeout_ms?: number;
  /** Longer pages are cut. Up to 20000000. Default 5000000. */
  max_bytes?: number;
  /** Accept a copy from memory up to this old. Default 0. */
  max_age_ms?: number;
}

export interface ScrapeRequest<
  F extends readonly Format[] = readonly Format[],
> extends ReadOptions<F> {
  url: string;
  /**
   * The `content_hash` of an earlier result with the same options. If the page still has it, the result is
   * `unchanged` and has no content.
   */
  if_hash?: string;
  /** The `etag` of an earlier result, for the site to say whether there is something new. Not with a browser. */
  etag?: string;
  /** The `last_modified` of an earlier result. Works like `etag`. */
  last_modified?: string;
}

/** A request without anything from an earlier result. It never comes back `unchanged`. */
export type FreshRequest<F extends readonly Format[] = readonly Format[]> =
  ScrapeRequest<F> & {
    if_hash?: undefined;
    etag?: undefined;
    last_modified?: undefined;
  };

export interface Attempt {
  engine: Engine;
  proxied: boolean;
  status?: number;
  outcome: "ok" | "needs_browser" | ErrorCode;
  duration_ms: number;
  bytes: number;
}

export interface Usage {
  duration_ms: number;
  bytes: number;
  proxy_bytes: number;
}

export interface PageError {
  code: ErrorCode;
  message: string;
  /** The same request may work later. */
  retryable: boolean;
  /** How long to wait before the next try, when the site has said so. */
  retry_after_ms?: number;
  /** What an `incomplete` page lacks, in the words of the request. */
  missing?: string[];
}

/**
 * The content may not be what you expect.
 *
 * - `main_content_fallback`: no part of the page is clearly the main one, so the content is all of it without menus.
 * - `hidden_text_removed`: the page holds text that visitors do not see, which was left out. `count` says how many parts.
 * - `page_unfinished`: the page was still loading when it was taken, or did not get its data, so something may be missing.
 * - `may_need_browser`: no browser has opened the page, and it looks as if scripts bring more of it. `count` says how many
 *   empty places it has.
 * - `frames_left_out`: frames of other sites are missing, because we may not read them. `count` says how many.
 * - `hidden_text_unchecked`: the browser could not work out what visitors do not see, so the content may hold such text.
 * - `pages_without_text`: some pages of a PDF are only pictures. `count` says how many.
 */
export interface Warning {
  code:
    | "main_content_fallback"
    | "hidden_text_removed"
    | "hidden_text_unchecked"
    | "page_unfinished"
    | "may_need_browser"
    | "frames_left_out"
    | "pages_without_text";
  message: string;
  count?: number;
}

interface ResultBase {
  url: string;
  fetched_at: string;
  /** The page was cut at a limit. */
  truncated: boolean;
  /** This is a copy from memory. */
  cached: boolean;
  /**
   * Stands for the text of the content. Missing if there is none, or if the page came only in part or with an
   * error. Such a read cannot be compared, so do not take it for a change.
   */
  content_hash?: string;
  /** How the site names this version of the page. Only from a plain read of the whole page. */
  etag?: string;
  last_modified?: string;
  /** What may be wrong with the content. */
  warnings: Warning[];
  attempts: Attempt[];
  usage: Usage;
}

/** The formats that were asked for. Without a fixed list, any of them may be there. */
type Content<F extends readonly Format[]> = F extends unknown
  ? number extends F["length"]
    ? Partial<FormatContent>
    : Pick<FormatContent, F[number]>
  : never;

export type PageRead<F extends readonly Format[] = readonly Format[]> =
  ResultBase & {
    ok: true;
    unchanged: false;
    final_url: string;
    status: number;
    content_type: string;
    engine: Engine;
    /** The matching texts, by the names in the request. */
    selectors?: Record<string, string[]>;
    error: null;
  } & Content<F>;

/** What was read of the page is as you know it, so its content is left out. `warnings` name what was not read. */
export interface PageUnchanged extends ResultBase {
  ok: true;
  unchanged: true;
  final_url: string;
  status: number;
  content_type?: string;
  engine: Engine;
  error: null;
}

/**
 * A page that is `incomplete`, `not_found_page` or `login_required` can come with content, to see what is there
 * instead. Others have none.
 */
export interface PageFailed extends ResultBase, Partial<FormatContent> {
  ok: false;
  unchanged: false;
  final_url?: string;
  status?: number;
  content_type?: string;
  engine?: Engine;
  selectors?: Record<string, string[]>;
  content_hash?: undefined;
  etag?: undefined;
  last_modified?: undefined;
  error: PageError;
}

/** Check `ok` first: it decides whether there is content or an `error`. */
export type ScrapeResult<F extends readonly Format[] = readonly Format[]> =
  PageRead<F> | PageFailed;

export interface Link {
  url: string;
  text: string;
  rel?: string;
}

export interface Image {
  url: string;
  alt: string;
  width?: number;
  height?: number;
}

export interface Form {
  action: string;
  method: string;
  name?: string;
  fields: FormField[];
}

export interface FormField {
  name: string;
  type: string;
  label?: string;
  required: boolean;
  options?: string[];
}

export interface Table {
  caption?: string;
  headers: string[];
  rows: string[][];
}

/** Facts about the HTML as it is written. What is in frames is not in it. */
export interface Details {
  /** What the relative addresses on the page are read against. */
  base: string;
  /** Missing if the head names none or more than one, or is broken. */
  canonical?: string;
  languages: {
    hreflang: string;
    /** As the page writes it. */
    href: string;
    url?: string;
    /** The element as the page writes it. */
    tag: string;
    repeated_attributes: boolean;
  }[];
  theme_color?: string;
  /** Those that the HTML names, not those in stylesheet files. */
  fonts: string[];
  /** Every one, also when the same address comes twice. */
  links: {
    /** As the page writes it. */
    href: string;
    /** Missing if no browser could open it. */
    url?: string;
    /** Empty if the link is hidden. */
    text: string;
    rel?: string[];
  }[];
  images: {
    url?: string;
    /** `null` if there is no alt attribute. Empty if the page says that the picture needs none. */
    alt: string | null;
    width?: number;
    height?: number;
    has_size: boolean;
    decorative: boolean;
    hidden: boolean;
    pixel: boolean;
    /** A JPEG or PNG, and the page offers no AVIF or WebP instead. */
    old_format: boolean;
  }[];
  forms: {
    name?: string;
    action?: string;
    method: string;
    submit?: string;
    fields: {
      name?: string;
      type: string;
      label?: string;
      placeholder?: string;
      required: boolean;
      hidden?: boolean;
      options?: { text: string; value?: string }[];
      /** A guess from the type or from English words beside it. `private` is for passwords and the numbers of cards, accounts and identity documents. */
      asks?:
        | "email"
        | "phone"
        | "website"
        | "message"
        | "name"
        | "consent"
        | "one_time_code"
        | "private";
    }[];
  }[];
  /** A guess from English words near the amount. */
  prices: {
    amount: number;
    currency: string;
    kind: "exact" | "from" | "range";
    sentence: string;
  }[];
  files: { kind: "script" | "style" | "font" | "image"; url: string }[];
  shape: { hash?: string; elements: number; reason?: string };
  scripts: {
    elements: number;
    scripts: number;
    running: number;
    links: number;
    links_that_need_scripts: number;
    characters: number;
  };
  /** Texts that nobody meant to publish. A guess: hidden text counts too, and `{{ name }}` with spaces is not found. */
  mistakes: {
    kind:
      | "template_token"
      | "placeholder_copy"
      | "truncated_description"
      | "broken_cell";
    text: string;
  }[];
  /** What an assistant in a browser, or a person with a screen reader, cannot make out. Hidden elements count too. The `title` of a field and the `aria-label` of a drawing in a button or link do not count as a name. */
  access: {
    unnamed_fields: number;
    unnamed_buttons: number;
    unnamed_links: number;
    /** Buttons that call themselves selected or invalid. */
    wrong_states: number;
    /** `div` and `span` elements that only say so to a mouse. */
    clickable_boxes: number;
    /** The forms that the page offers to assistants by WebMCP. */
    tools: { name: string; description: string; usable: boolean }[];
  };
  /** The lists that hold only a part. */
  incomplete?: ("languages" | "prices" | "mistakes" | "asks")[];
}

/** What the page says about itself. Dates are as the page writes them. */
export interface Metadata {
  title?: string;
  description?: string;
  canonical?: string;
  language?: string;
  robots?: string;
  /** The page asks search engines not to list it. */
  noindex: boolean;
  author?: string;
  published_at?: string;
  modified_at?: string;
  site_name?: string;
  image?: string;
  favicon?: string;
  /** `og:` tags without the prefix. */
  open_graph?: Record<string, string>;
  /** `twitter:` tags without the prefix. */
  twitter?: Record<string, string>;
  /** Other languages and feeds. */
  alternates?: { url: string; language?: string; type?: string }[];
  headings?: { level: number; text: string }[];
}

export interface ExtractRequest extends ScrapeRequest {
  /** The JSON Schema to fill in. */
  schema: object | boolean;
  /** Extra guidance for the model. */
  instructions?: string;
  provider?: "anthropic" | "openai" | "openai_compatible";
  model?: string;
}

interface ExtractBase {
  /** What does not match the schema. */
  problems: string[];
  /** The page that was read. */
  page: ScrapeResult | PageUnchanged;
  usage: ExtractUsage;
}

/** `valid` says whether there is `data`. `error` says why there was no answer to check, unless `page.unchanged` does. */
export type ExtractResult<T = unknown> = ExtractBase &
  (
    | { ok: true; valid: true; data: T; error: null }
    | { ok: true; valid: false; data: null; error: null }
    | { ok: false; valid: false; data: null; error: PageError }
  );

export interface ExtractUsage {
  provider?: string;
  model?: string;
  input_tokens: number;
  output_tokens: number;
}

export interface MapRequest {
  /** Any page of the site. */
  url: string;
  /** Up to 50000. Default 1000. */
  limit?: number;
  /** Only addresses that contain all these words. */
  search?: string;
  include_subdomains?: boolean;
}

export type MapResult = {
  url: string;
  urls: string[];
  /** There were more than the limit. */
  truncated: boolean;
} & ({ ok: true; error: null } | { ok: false; error: PageError });

export interface CrawlRequest<
  F extends readonly Format[] = readonly Format[],
> extends ReadOptions<F> {
  url: string;
  /** The most pages to read, up to 10000. Default 50. */
  limit?: number;
  /** How many links away from the first page to go. Default 3. Zero reads just the first page. */
  max_depth?: number;
  /** Only follow addresses that match one of these. `*` stands for anything, as in `/blog/*`. */
  include?: readonly string[];
  /** Do not follow addresses that match one of these. */
  exclude?: readonly string[];
  include_subdomains?: boolean;
  /** Also read PDF files. Default `false`. */
  include_pdfs?: boolean;
}

export type CrawlItem<F extends readonly Format[] = readonly Format[]> =
  ScrapeResult<F> & {
    /** How many links away from the first page. */
    depth: number;
  };

export interface CrawlSummary {
  /** How many pages were tried. */
  pages: number;
  ok: number;
  failed: number;
  /** How many addresses the crawl knows of. */
  found: number;
  /** There were more pages to read. */
  limit_reached: boolean;
  duration_ms: number;
  bytes: number;
  proxy_bytes: number;
}

export interface BatchRequest<
  F extends readonly Format[] = readonly Format[],
> extends ReadOptions<F> {
  /** Up to 1000 addresses. */
  urls: readonly string[];
}

export type BatchItem<F extends readonly Format[] = readonly Format[]> =
  ScrapeResult<F> & {
    /** The place of the address in `urls`, from 0. */
    index: number;
  };
