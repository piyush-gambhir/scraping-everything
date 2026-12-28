/** The favicon's page. Inside out, it also reads on the site's own colour. */
export function SiteMark({ insideOut = false }: { insideOut?: boolean }) {
  const [paper, print] = insideOut ? ["#fff", "#0c7a4d"] : ["#0c7a4d", "#fff"];

  return (
    <svg viewBox="2 2 20 20" aria-hidden="true" className="size-6 shrink-0">
      <rect x="2" y="2" width="20" height="20" rx="5" fill={paper} />
      <path d="M6 7h12M6 12h5M6 17h5" stroke={print} strokeWidth="2" />
      <rect x="13" y="10.5" width="5.5" height="8" rx="1" fill={print} />
    </svg>
  );
}
