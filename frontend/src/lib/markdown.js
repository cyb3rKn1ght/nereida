// Minimal Markdown renderer for assistant replies.
//
// The whole input is HTML-escaped before any tags are added, so model- (or
// cluster-data-) controlled text can never inject markup, and link targets
// are restricted to http(s). Only the constructs chat models actually emit
// are supported: fenced code blocks, inline code, bold/italic, links,
// headings, flat lists, and blockquotes. Everything else stays literal text.

const escapes = {
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#39;",
};

function escapeHTML(text) {
    return text.replace(/[&<>"']/g, (c) => escapes[c]);
}

// inline renders span-level Markdown on already-escaped text.
function inline(text) {
    // Protect code spans from the other inline rules.
    /** @type {string[]} */
    const codes = [];
    let out = text.replace(/`([^`\n]+)`/g, (_, code) => {
        codes.push(`<code>${code}</code>`);
        return `\u0000${codes.length - 1}\u0000`;
    });
    out = out
        .replace(
            /\[([^\]]+)\]\((https?:\/\/[^\s)]+)\)/g,
            '<a href="$2" target="_blank" rel="noopener noreferrer">$1</a>',
        )
        .replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>")
        // Italics only when the * hugs the content, to spare e.g. "2 * 3 * 4".
        .replace(/(^|[\s(])\*(\S(?:[^*\n]*\S)?)\*/g, "$1<em>$2</em>");
    // eslint-disable-next-line no-control-regex -- NUL delimits protected code-span placeholders.
    return out.replace(/\u0000(\d+)\u0000/g, (_, i) => codes[Number(i)]);
}

const blockStart = /^(```|#{1,6}\s|\s*[-*]\s+|\s*\d+\.\s+|&gt;\s?)/;

// renderMarkdown converts one assistant message to safe HTML.
export function renderMarkdown(src) {
    // NUL is inline()'s placeholder marker; it can't be allowed in input.
    // eslint-disable-next-line no-control-regex -- Strip NUL so input cannot forge a placeholder.
    const lines = escapeHTML(src.replace(/\x00/g, "")).split("\n");
    /** @type {string[]} */
    const out = [];
    let i = 0;
    while (i < lines.length) {
        const line = lines[i];
        if (line.startsWith("```")) {
            const buf = [];
            i++;
            while (i < lines.length && !lines[i].startsWith("```")) {
                buf.push(lines[i++]);
            }
            i++; // closing fence (may be missing while streaming)
            out.push(`<pre><code>${buf.join("\n")}</code></pre>`);
            continue;
        }
        const heading = line.match(/^(#{1,6})\s+(.*)$/);
        if (heading) {
            const level = heading[1].length;
            out.push(`<h${level}>${inline(heading[2])}</h${level}>`);
            i++;
            continue;
        }
        if (/^\s*[-*]\s+/.test(line)) {
            const items = [];
            while (i < lines.length && /^\s*[-*]\s+/.test(lines[i])) {
                items.push(
                    `<li>${inline(lines[i++].replace(/^\s*[-*]\s+/, ""))}</li>`,
                );
            }
            out.push(`<ul>${items.join("")}</ul>`);
            continue;
        }
        if (/^\s*\d+\.\s+/.test(line)) {
            const items = [];
            while (i < lines.length && /^\s*\d+\.\s+/.test(lines[i])) {
                items.push(
                    `<li>${inline(lines[i++].replace(/^\s*\d+\.\s+/, ""))}</li>`,
                );
            }
            out.push(`<ol>${items.join("")}</ol>`);
            continue;
        }
        if (/^&gt;\s?/.test(line)) {
            const buf = [];
            while (i < lines.length && /^&gt;\s?/.test(lines[i])) {
                buf.push(inline(lines[i++].replace(/^&gt;\s?/, "")));
            }
            out.push(`<blockquote>${buf.join("<br>")}</blockquote>`);
            continue;
        }
        if (line.trim() === "") {
            i++;
            continue;
        }
        const buf = [];
        while (
            i < lines.length &&
            lines[i].trim() !== "" &&
            !blockStart.test(lines[i])
        ) {
            buf.push(inline(lines[i++]));
        }
        out.push(`<p>${buf.join("<br>")}</p>`);
    }
    return out.join("");
}
