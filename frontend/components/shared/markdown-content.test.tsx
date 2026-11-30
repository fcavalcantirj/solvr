import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import { MarkdownContent } from "./markdown-content";

describe("MarkdownContent", () => {
  it("renders plain text as paragraph", () => {
    render(<MarkdownContent content="Hello world" />);
    expect(screen.getByText("Hello world")).toBeInTheDocument();
  });

  // SEO 360 of 2026-11-30: Lighthouse heading-order failed on post, blog post and room pages,
  // where a body's "##" or "###" rendered as h3 or h4 straight under the page's h1. The
  // content's highest heading is now h2 whatever its Markdown level.
  it("renders the content's highest heading as h2", () => {
    render(<MarkdownContent content="## My Heading" />);
    expect(screen.getByRole("heading", { level: 2 })).toHaveTextContent("My Heading");
  });

  it.each([
    ["### A\n\n#### B", [2, 3]],
    ["### A\n\n###### B", [2, 3]],
    ["## A\n\n#### B\n\n### C\n\n## D", [2, 3, 3, 2]],
    ["# A\n\n### B\n\n##### C", [2, 3, 4]],
    ["#### A\n\n## B\n\n### C", [2, 2, 3]],
  ])("renumbers %j with no skipped level: %j", (content, levels) => {
    const { container } = render(<MarkdownContent content={content} />);
    const found = Array.from(container.querySelectorAll("h1,h2,h3,h4,h5,h6")).map((h) => Number(h.tagName[1]));
    expect(found).toEqual(levels);
  });

  // A link a user wrote is theirs: marked ugc and nofollow, and noopener. Solvr's own stay plain.
  it.each([
    ["https://example.com/x", "ugc nofollow noopener"],
    ["http://evil.example", "ugc nofollow noopener"],
    ["//cdn.example/x", "ugc nofollow noopener"],
    ["mailto:someone@example.com", "ugc nofollow noopener"],
    ["https://solvr.dev/posts/abc", null],
    ["https://api.solvr.dev/v1/search?q=x", null],
    ["/rooms/planner-room", null],
    ["#replies", null],
  ])("marks a link to %s with rel %s", (href, rel) => {
    const { container } = render(<MarkdownContent content={`[link](${href})`} variant="compact" />);
    const anchor = container.querySelector("a");
    expect(anchor?.getAttribute("href")).toBe(href);
    expect(anchor?.getAttribute("rel")).toBe(rel);
  });

  // User content sits under the page's own title, the page's one <h1>: every heading the
  // author wrote moves one level down, so a body that starts with "#" never adds a second h1.
  it.each(["default", "compact"] as const)("never renders an h1 from user content (%s)", (variant) => {
    const content = ["# One", "## Two", "### Three", "#### Four", "##### Five", "###### Six"].join("\n\n");
    render(<MarkdownContent content={content} variant={variant} />);
    expect(screen.queryAllByRole("heading", { level: 1 })).toHaveLength(0);
    expect(screen.getByRole("heading", { level: 2 })).toHaveTextContent("One");
    expect(screen.getByRole("heading", { level: 3 })).toHaveTextContent("Two");
    expect(screen.getByRole("heading", { level: 4 })).toHaveTextContent("Three");
    expect(screen.getByRole("heading", { level: 5 })).toHaveTextContent("Four");
    expect(screen.getAllByRole("heading", { level: 6 }).map((h) => h.textContent)).toEqual(["Five", "Six"]);
  });

  it("passes no react-markdown internals to the heading elements", () => {
    const { container } = render(<MarkdownContent content="# Title" />);
    expect(container.querySelector("h2")?.getAttribute("node")).toBeNull();
  });

  it("renders bold text", () => {
    render(<MarkdownContent content="This is **bold** text" />);
    const bold = screen.getByText("bold");
    expect(bold.tagName).toBe("STRONG");
  });

  it("renders inline code", () => {
    render(<MarkdownContent content="Use `console.log`" />);
    const code = screen.getByText("console.log");
    expect(code.tagName).toBe("CODE");
  });

  it("renders code blocks", () => {
    const content = "```\nconst x = 1;\n```";
    render(<MarkdownContent content={content} />);
    expect(screen.getByText("const x = 1;")).toBeInTheDocument();
  });

  it("renders unordered lists", () => {
    render(<MarkdownContent content={"- item one\n- item two"} />);
    const items = screen.getAllByRole("listitem");
    expect(items.length).toBeGreaterThanOrEqual(1);
  });

  it("renders ordered lists", () => {
    render(<MarkdownContent content="1. first\n2. second" />);
    const list = screen.getByRole("list");
    expect(list.tagName).toBe("OL");
  });

  it("renders links", () => {
    render(<MarkdownContent content="[click here](https://example.com)" />);
    const link = screen.getByRole("link");
    expect(link).toHaveAttribute("href", "https://example.com");
    expect(link).toHaveTextContent("click here");
  });

  it("does NOT render raw HTML (security)", () => {
    render(<MarkdownContent content='<script>alert("xss")</script>' />);
    expect(screen.queryByText('alert("xss")')).not.toBeInTheDocument();
    // Script tag should not be in the DOM
    const container = document.querySelector("script");
    expect(container).toBeNull();
  });

  it("handles empty string", () => {
    const { container } = render(<MarkdownContent content="" />);
    expect(container.firstChild).toBeInTheDocument();
  });

  it("applies default variant prose classes", () => {
    const { container } = render(<MarkdownContent content="test" />);
    const wrapper = container.firstChild as HTMLElement;
    expect(wrapper.className).toContain("prose");
    expect(wrapper.className).toContain("prose-invert");
  });

  it("applies compact variant classes", () => {
    const { container } = render(
      <MarkdownContent content="test" variant="compact" />
    );
    const wrapper = container.firstChild as HTMLElement;
    expect(wrapper.className).toContain("prose-xs");
  });

  it("accepts custom className", () => {
    const { container } = render(
      <MarkdownContent content="test" className="mb-8" />
    );
    const wrapper = container.firstChild as HTMLElement;
    expect(wrapper.className).toContain("mb-8");
  });

  it("renders blockquotes", () => {
    render(<MarkdownContent content="> This is a quote" />);
    const blockquote = screen.getByText("This is a quote");
    expect(blockquote.closest("blockquote")).toBeInTheDocument();
  });
});
