// Example records in the shape the API returns. Nothing here is fetched.

export type JobStatus = "pending" | "processing" | "completed" | "failed";

export type SampleResult = {
  url: string;
  status: JobStatus;
  data?: Record<string, unknown>;
  error_message?: string;
  provider_used?: string;
  cost_estimate: number;
};

export type SampleJob = {
  id: string;
  name: string;
  schema: string;
  status: JobStatus;
  total_urls: number;
  completed_urls: number;
  failed_urls: number;
  total_cost: number;
  total_tokens: number;
  created_at: string;
  results: SampleResult[];
};

export const SAMPLE_JOBS: SampleJob[] = [
  {
    id: "job-kitchen",
    name: "Kitchen catalogue",
    schema: "ecommerce_product",
    status: "processing",
    total_urls: 120,
    completed_urls: 87,
    failed_urls: 3,
    total_cost: 0.0214,
    total_tokens: 121840,
    created_at: "Today, 10:45",
    results: [
      {
        url: "https://shop.example/kettles/enamel-camp-kettle",
        status: "completed",
        data: { title: "Enamel camp kettle, 1.6 L", price: 48, rating: 4.7 },
        provider_used: "openai",
        cost_estimate: 0.0002,
      },
      {
        url: "https://shop.example/pans/carbon-steel-26",
        status: "completed",
        data: { title: "Carbon steel pan, 26 cm", price: 39.5, rating: 4.5 },
        provider_used: "openai",
        cost_estimate: 0.0003,
      },
      {
        url: "https://shop.example/knives/paring",
        status: "failed",
        error_message: "'price' is a required property",
        provider_used: "openai",
        cost_estimate: 0.0002,
      },
    ],
  },
  {
    id: "job-science-news",
    name: "Science news, March",
    schema: "news_article",
    status: "completed",
    total_urls: 40,
    completed_urls: 40,
    failed_urls: 0,
    total_cost: 0.0312,
    total_tokens: 168200,
    created_at: "Today, 08:12",
    results: [
      {
        url: "https://news.example/science/tide-clock",
        status: "completed",
        data: {
          headline: "A harbour town rebuilds its 1880s tide clock",
          author: "Ines Okafor",
          publish_date: "2026-03-14",
        },
        provider_used: "google",
        cost_estimate: 0.0008,
      },
    ],
  },
  {
    id: "job-kettle",
    name: "Enamel camp kettle",
    schema: "ecommerce_product",
    status: "completed",
    total_urls: 1,
    completed_urls: 1,
    failed_urls: 0,
    total_cost: 0.0002,
    total_tokens: 1284,
    created_at: "Yesterday, 17:30",
    results: [
      {
        url: "https://shop.example/kettles/enamel-camp-kettle",
        status: "completed",
        data: { title: "Enamel camp kettle, 1.6 L", price: 48, rating: 4.7 },
        provider_used: "openai",
        cost_estimate: 0.0002,
      },
    ],
  },
  {
    id: "job-careers",
    name: "Careers page",
    schema: "job_listing",
    status: "failed",
    total_urls: 1,
    completed_urls: 0,
    failed_urls: 1,
    total_cost: 0,
    total_tokens: 0,
    created_at: "Yesterday, 16:02",
    results: [
      {
        url: "https://careers.example/jobs/data-engineer",
        status: "failed",
        error_message: "Blocked by robots.txt",
        cost_estimate: 0,
      },
    ],
  },
];

export const SAMPLE_USAGE = [
  { provider: "OpenAI", requests: 1840, tokens: 2310000, cost: 0.41 },
  { provider: "Google Gemini", requests: 920, tokens: 1480000, cost: 0.19 },
  { provider: "Anthropic", requests: 130, tokens: 205000, cost: 0.31 },
];

export const SAMPLE_EVENTS = [
  { time: "Today, 10:45", event: "Job started", detail: "Kitchen catalogue" },
  {
    time: "Today, 08:19",
    event: "Webhook sent",
    detail: "completed, Science news, March",
  },
  {
    time: "Today, 08:14",
    event: "Provider changed",
    detail: "OpenAI did not respond, Google Gemini used instead",
  },
  { time: "Yesterday, 16:02", event: "Job failed", detail: "Careers page" },
];
