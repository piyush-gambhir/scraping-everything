// Lists the texts and links of one document that a visitor can see, block by block. A cookie notice is left
// out: a known consent tool, or a layer over the page that talks about cookies.
const tool = /onetrust|cookiebot|cookieconsent|cookie-?(banner|notice|bar|law|popup|modal|consent)|cookieyes|\bcky-|didomi|usercentrics|osano|truste|qc-cmp|sp_message|consent-?(banner|manager|modal|popup)|cmp-?(container|root|banner)|gdpr/i;
const words = /cookie|consent|datenschutz|gdpr|your privacy|vos données|privacidad/i;
const skipped = new Set(["SCRIPT", "STYLE", "NOSCRIPT", "TEMPLATE", "SVG", "TEXTAREA", "SELECT", "VIDEO", "AUDIO", "CANVAS", "OBJECT", "IFRAME", "HEAD"]);
const blocks = [], links = new Set();
let line = "", shadowed = 0, notices = 0, inShadow = 0;
const width = Math.max(innerWidth, document.documentElement.scrollWidth);
const flush = () => { const t = line.replace(/\s+/g, " ").trim(); line = ""; if (t && blocks.length < 20000) { blocks.push(t); if (inShadow) shadowed++ } };
const range = document.createRange();
const isNotice = (e, s) => {
	const name = e.id + " " + (typeof e.className === "string" ? e.className : "");
	const layer = s.position === "fixed" || s.position === "sticky" || /dialog/.test(e.getAttribute("role") || "") || e.tagName === "DIALOG";
	if (e === document.body || e === document.documentElement || !tool.test(name) && !layer) return false;
	const text = e.textContent + (e.shadowRoot ? [...e.shadowRoot.querySelectorAll(":not(style, script)")].map(c => c.childElementCount ? "" : c.textContent).join(" ") : "");
	return text.length < (tool.test(name) ? 20000 : 5000) && !e.querySelector("main, h1") && (tool.test(name) || words.test(text));
};
// What is cut to nothing is for screen readers.
const cuts = (e, s) => {
	if (s.overflowX === "visible" && s.clip === "auto" && s.clipPath === "none") return false;
	const r = e.getBoundingClientRect();
	return r.width <= 1 || r.height <= 1 || /^rect\((0|1)px,? (0|1)px,? (0|1)px,? (0|1)px\)|^inset\((50|100)%/.test(s.clip === "auto" ? s.clipPath : s.clip);
};
const visit = (n, seen, cut) => {
	if (n.nodeType === 3) {
		if (!seen || cut) return;
		if (!n.data.trim()) { line += " "; return }
		range.selectNodeContents(n);
		for (const r of range.getClientRects()) {
			if (r.width > 1 && r.height > 1 && r.right + scrollX > 0 && r.left + scrollX < width && r.bottom + scrollY > 0) { line += n.data; return }
		}
		return;
	}
	if (n.nodeType !== 1 || skipped.has(n.tagName.toUpperCase())) return;
	if (n.tagName === "BR") { flush(); return }
	const s = getComputedStyle(n);
	if (s.display === "none" || parseFloat(s.opacity) === 0) return;
	if (isNotice(n, s)) { notices++; return }
	const breaks = s.display !== "inline" && s.display !== "contents" && !s.display.startsWith("ruby");
	if (breaks) flush();
	seen = s.visibility === "visible" && parseFloat(s.fontSize) > 1;
	cut = cut || cuts(n, s);
	if (n.tagName === "A" && /^https?:/.test(n.href) && seen && !cut) {
		const r = n.getBoundingClientRect();
		if (r.right + scrollX > 0 && r.left + scrollX < width && r.bottom + scrollY > 0) links.add(n.href);
	}
	if (n.shadowRoot) {
		flush();
		inShadow++;
		for (const c of n.shadowRoot.childNodes) visit(c, seen, cut);
		flush();
		inShadow--;
	} else {
		const given = n.tagName === "SLOT" ? n.assignedNodes() : [];
		for (const c of given.length ? given : n.childNodes) visit(c, seen, cut);
	}
	if (breaks) flush();
};
if (document.body) visit(document.body, true, false);
flush();
return {title: document.title, blocks, links: [...links], shadowed, notices};
