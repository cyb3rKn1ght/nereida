import { describe, expect, it } from "vitest";

import { renderMarkdown } from "./markdown.js";

describe("renderMarkdown", () => {
    it("escapes HTML so model output cannot inject markup", () => {
        expect(renderMarkdown('<img src=x onerror="pwn()"> & <b>hi</b>')).toBe(
            "<p>&lt;img src=x onerror=&quot;pwn()&quot;&gt; &amp; &lt;b&gt;hi&lt;/b&gt;</p>",
        );
    });

    it("escapes HTML inside code spans and fences", () => {
        expect(renderMarkdown("`<script>`")).toBe(
            "<p><code>&lt;script&gt;</code></p>",
        );
        expect(renderMarkdown("```\n<script>alert(1)</script>\n```")).toBe(
            "<pre><code>&lt;script&gt;alert(1)&lt;/script&gt;</code></pre>",
        );
    });

    it("renders bold, italics, and inline code", () => {
        expect(renderMarkdown("you mean **PVCs**: persistent claims")).toBe(
            "<p>you mean <strong>PVCs</strong>: persistent claims</p>",
        );
        expect(
            renderMarkdown("see *kubectl get pvc* or `kubectl get pv`"),
        ).toBe(
            "<p>see <em>kubectl get pvc</em> or <code>kubectl get pv</code></p>",
        );
    });

    it("leaves bare asterisks in math-ish text alone", () => {
        expect(renderMarkdown("2 * 3 * 4 = 24")).toBe("<p>2 * 3 * 4 = 24</p>");
    });

    it("does not apply inline rules inside code spans", () => {
        expect(renderMarkdown("`a ** b` and `*glob*`")).toBe(
            "<p><code>a ** b</code> and <code>*glob*</code></p>",
        );
    });

    it("renders headings, lists, and blockquotes", () => {
        expect(
            renderMarkdown("## Diagnosis\n- pod is *pending*\n- node full"),
        ).toBe(
            "<h2>Diagnosis</h2><ul><li>pod is <em>pending</em></li><li>node full</li></ul>",
        );
        expect(renderMarkdown("1. first\n2. second")).toBe(
            "<ol><li>first</li><li>second</li></ol>",
        );
        expect(renderMarkdown("> quoted\n> lines")).toBe(
            "<blockquote>quoted<br>lines</blockquote>",
        );
    });

    it("splits paragraphs on blank lines and keeps single newlines as breaks", () => {
        expect(renderMarkdown("one\ntwo\n\nthree")).toBe(
            "<p>one<br>two</p><p>three</p>",
        );
    });

    it("links only http(s) targets", () => {
        expect(renderMarkdown("[docs](https://kubernetes.io)")).toBe(
            '<p><a href="https://kubernetes.io" target="_blank" rel="noopener noreferrer">docs</a></p>',
        );
        expect(renderMarkdown("[x](javascript:alert(1))")).toBe(
            "<p>[x](javascript:alert(1))</p>",
        );
    });

    it("renders an unterminated fence as code while streaming", () => {
        expect(renderMarkdown("```yaml\nkind: Pod")).toBe(
            "<pre><code>kind: Pod</code></pre>",
        );
    });

    it("ignores NUL bytes so placeholders cannot be spoofed", () => {
        const nul = String.fromCharCode(0);
        expect(renderMarkdown("`x` " + nul + "0" + nul)).toBe(
            "<p><code>x</code> 0</p>",
        );
    });
});
