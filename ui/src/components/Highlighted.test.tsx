// @vitest-environment happy-dom
import { describe, expect, it, vi } from "vitest";
import { render } from "../test/dom";
import { HighlightedLine, useHighlighted } from "./Highlighted";

/** A file as the Repos file view shows it: each line highlighted, or plain until it is. */
function Code({ path, text }: { path: string; text: string }) {
  const lines = useHighlighted(path, text);
  return (
    <pre>
      {text.split("\n").map((line, i) => (
        // biome-ignore lint/suspicious/noArrayIndexKey: positional
        <div key={i}>{lines?.[i] ? <HighlightedLine pieces={lines[i]} /> : line}</div>
      ))}
    </pre>
  );
}

const tokens = () => document.querySelectorAll(".token").length;

describe("highlighted code", () => {
  it("shows code as text, never as HTML", async () => {
    const text = 'const s = "<img src=x onerror=alert(1)>";\n// <script>alert(2)</script>';
    await render(<Code path="x.ts" text={text} />);
    await vi.waitFor(() => expect(tokens()).toBeGreaterThan(0));
    expect(document.querySelector("img, script")).toBeNull();
    expect(document.querySelector("pre")?.textContent).toBe(text.replace("\n", ""));
  });

  it("leaves a file in another language plain", async () => {
    await render(<Code path="notes.txt" text={"const n = 1;"} />);
    await new Promise((r) => setTimeout(r, 50));
    expect(tokens()).toBe(0);
  });

  it("highlights a file of 5,000 lines", async () => {
    await render(<Code path="big.go" text={Array(5000).fill("x := 1").join("\n")} />);
    await vi.waitFor(() => expect(tokens()).toBeGreaterThan(0), { timeout: 3000 });
  });

  it("leaves a file past 5,000 lines plain", async () => {
    await render(<Code path="big.go" text={Array(5001).fill("x := 1").join("\n")} />);
    await new Promise((r) => setTimeout(r, 200));
    expect(tokens()).toBe(0);
  });
});
