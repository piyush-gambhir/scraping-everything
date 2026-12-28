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
  min_value?: number;
  max_value?: number;
  max_length?: number;
  allowed_values?: string[];
  array_item_type?: FieldType;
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
      {
        ...field("price", "float", "Current product price", true),
        min_value: 0,
      },
      {
        ...field("original_price", "float", "Original price before discount"),
        min_value: 0,
      },
      field("description", "string", "Product description"),
      field("brand", "string", "Brand name"),
      {
        ...field("availability", "string", "Stock availability status"),
        allowed_values: ["in_stock", "out_of_stock", "limited", "pre_order"],
      },
      {
        ...field("rating", "float", "Average customer rating"),
        min_value: 0, max_value: 5,
      },
      {
        ...field("review_count", "integer", "Number of customer reviews"),
        min_value: 0,
      },
      {
        ...field("images", "array", "Product image URLs"),
        array_item_type: "url",
      },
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
      {
        ...field("summary", "string", "Article summary or excerpt"),
        max_length: 500,
      },
      field("category", "string", "Article category or section"),
      {
        ...field("tags", "array", "Article tags or keywords"),
        array_item_type: "string",
      },
    ],
  },
  {
    name: "job_listing",
    description: "Extract job posting information",
    fields: [
      field("title", "string", "Job title", true),
      field("company", "string", "Company name", true),
      field("location", "string", "Job location"),
      {
        ...field("salary_min", "integer", "Minimum salary"),
        min_value: 0,
      },
      {
        ...field("salary_max", "integer", "Maximum salary"),
        min_value: 0,
      },
      {
        ...field("job_type", "string", "Employment type"),
        allowed_values: ["full_time", "part_time", "contract", "internship", "remote"],
      },
      field("description", "string", "Job description"),
      {
        ...field("requirements", "array", "Job requirements"),
        array_item_type: "string",
      },
    ],
  },
];
