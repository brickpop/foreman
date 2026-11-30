// @vitest-environment happy-dom
import { expect, it, vi } from "vitest";
import { render } from "../../test/dom";
import { FilePath } from "./Review";

vi.mock("@tanstack/react-router", () => ({ Link: () => null, useNavigate: () => () => {} }));

const parts = () =>
  [...(document.querySelector("[title]")?.children ?? [])].map((e) => e.textContent);

it("keeps a file's name whole, apart from its folders, which alone are cut", async () => {
  await render(<FilePath path="ui/src/screens/project/Review.tsx" />);
  expect(parts()).toEqual(["ui/src/screens/project", "/Review.tsx"]);
  expect(document.querySelector("[title]")?.getAttribute("title")).toBe(
    "ui/src/screens/project/Review.tsx",
  );
  // The folders cut with "…" when short of room; the name never.
  expect(document.querySelector("[title] > :first-child")?.className).toContain("truncate");
  expect(document.querySelector("[title] > :last-child")?.className).toContain("shrink-0");
});

it("shows a file at the root as its name alone, and a rename's old path in the tooltip too", async () => {
  await render(<FilePath from="old.md" path="README.md" />);
  expect(parts()).toEqual(["old.md → ", "README.md"]);
  expect(document.querySelector("[title]")?.getAttribute("title")).toBe("old.md → README.md");
});
