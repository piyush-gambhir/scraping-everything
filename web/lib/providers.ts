export const PROVIDERS = [
  { id: "openai", name: "OpenAI", env: ["OPENAI_API_KEY"] },
  { id: "anthropic", name: "Anthropic", env: ["ANTHROPIC_API_KEY"] },
  { id: "google", name: "Google Gemini", env: ["GOOGLE_API_KEY"] },
  {
    id: "azure_openai",
    name: "Azure OpenAI",
    env: ["AZURE_OPENAI_API_KEY", "AZURE_OPENAI_ENDPOINT"],
  },
  { id: "together", name: "Together AI", env: ["TOGETHER_API_KEY"] },
  { id: "nvidia", name: "NVIDIA NIM", env: ["NVIDIA_API_KEY"] },
];

/** How the extraction engine picks a provider for a request. */
export const SELECTION = [
  {
    title: "Your choice first",
    description:
      "Set preferred_provider on a request, and it is used if it is healthy.",
  },
  {
    title: "Otherwise the cheapest",
    description:
      "The cost is estimated for each healthy provider, and the lowest wins.",
  },
  {
    title: "Then a fallback",
    description:
      "If the call fails, the request is tried again with other providers.",
  },
  {
    title: "The cost is on the result",
    description:
      "Each result lists its provider, model, tokens and estimated cost.",
  },
];
