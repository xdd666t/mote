import { Marked } from "marked";
import DOMPurify from "dompurify";

const SAFE_URL_SCHEME_RE = /^(?:https?:|mailto:)/i;

const releaseNotesMarked = new Marked({
  gfm: true,
  breaks: true,
  async: false,
});

releaseNotesMarked.use({
  renderer: {
    link({ href, title, tokens }) {
      const text = this.parser.parseInline(tokens);
      const safeHref = typeof href === "string" ? href.trim() : "";
      if (!safeHref || !SAFE_URL_SCHEME_RE.test(safeHref)) {
        return text;
      }
      const titleAttr = title ? ` title="${escapeHtmlAttr(title)}"` : "";
      return `<a href="${escapeHtmlAttr(safeHref)}"${titleAttr} target="_blank" rel="noopener noreferrer">${text}</a>`;
    },
  },
});

function escapeHtmlAttr(value: string): string {
  return value
    .replace(/&/g, "&amp;")
    .replace(/"/g, "&quot;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;");
}

const ALLOWED_TAGS = [
  "p",
  "br",
  "strong",
  "b",
  "em",
  "i",
  "del",
  "s",
  "code",
  "pre",
  "ul",
  "ol",
  "li",
  "h1",
  "h2",
  "h3",
  "h4",
  "h5",
  "h6",
  "blockquote",
  "hr",
  "a",
  "table",
  "thead",
  "tbody",
  "tr",
  "th",
  "td",
  "input",
];

const ALLOWED_ATTR = ["href", "title", "target", "rel", "type", "checked", "disabled", "align"];

export function renderReleaseNotesMarkdown(markdown: string): string {
  const normalized = markdown.replace(/\r\n/g, "\n").trim();
  if (!normalized) return "";

  const parsed = releaseNotesMarked.parse(normalized, { async: false });
  const rawHtml = typeof parsed === "string" ? parsed : "";
  if (!rawHtml) return "";

  return DOMPurify.sanitize(rawHtml, {
    ALLOWED_TAGS,
    ALLOWED_ATTR,
  });
}
