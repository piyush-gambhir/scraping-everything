export const FIELD_TYPES = [
  "string",
  "integer",
  "float",
  "boolean",
  "array",
  "object",
  "date",
  "url",
  "email",
] as const;

export type FieldType = (typeof FIELD_TYPES)[number];

export type SchemaField = {
  name: string;
  type: FieldType;
  description: string;
  required: boolean;
};

export type ExtractionSchema = {
  name: string;
  description: string;
  fields: SchemaField[];
};

const field = (
  name: string,
  type: FieldType,
  description: string,
  required = false,
): SchemaField => ({ name, type, description, required });

/** The templates served by `GET /api/v1/platform/schemas/templates`. */
export const TEMPLATES: ExtractionSchema[] = [
  {
    name: "ecommerce_product",
    description: "Extract product information from e-commerce pages",
    fields: [
      field("title", "string", "Product title or name", true),
      field("price", "float", "Current product price", true),
      field("original_price", "float", "Original price before discount"),
      field("description", "string", "Product description"),
      field("brand", "string", "Brand name"),
      field("availability", "string", "Stock availability status"),
      field("rating", "float", "Average customer rating"),
      field("review_count", "integer", "Number of customer reviews"),
      field("images", "array", "Product image URLs"),
    ],
  },
  {
    name: "news_article",
    description: "Extract article information from news websites",
    fields: [
      field("headline", "string", "Article headline or title", true),
      field("author", "string", "Article author name"),
      field("publish_date", "date", "Article publication date"),
      field("content", "string", "Full article content/body", true),
      field("summary", "string", "Article summary or excerpt"),
      field("category", "string", "Article category or section"),
      field("tags", "array", "Article tags or keywords"),
    ],
  },
  {
    name: "job_listing",
    description: "Extract job posting information",
    fields: [
      field("title", "string", "Job title", true),
      field("company", "string", "Company name", true),
      field("location", "string", "Job location"),
      field("salary_min", "integer", "Minimum salary"),
      field("salary_max", "integer", "Maximum salary"),
      field("job_type", "string", "Employment type"),
      field("description", "string", "Job description"),
      field("requirements", "array", "Job requirements"),
    ],
  },
];
