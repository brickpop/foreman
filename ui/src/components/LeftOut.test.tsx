// @vitest-environment happy-dom
import { act } from "react";
import { expect, it, vi } from "vitest";
import type { Project } from "../api/client";
import { leftOut } from "../app/deploy";
import { render } from "../test/dom";
import { LeftOut } from "./LeftOut";

vi.mock("@tanstack/react-router", async () => {
  const { forwardRef } = await import("react");
  return {
    Link: forwardRef<HTMLAnchorElement, Record<string, unknown>>(
      ({ to, params, ...props }, ref) => <a ref={ref} href="#repos" {...props} />,
    ),
  };
});

const repo = (id: string, problem = "") => ({ id, name: "", problem }) as Project["repos"][number];
const project = (repos: Project["repos"]) => ({ id: "p", repos }) as Project;

async function show(p: Project, deploying = false) {
  const out = leftOut(p);
  if (!out) throw new Error("nothing left out");
  await render(<LeftOut project={p} out={out} deploying={deploying} />);
  return document.body.textContent ?? "";
}

it("names the repos left out, and in the Deploy dialog what Deploy does without them", async () => {
  expect(await show(project([repo("web"), repo("gitmate", "not on this machine yet")]))).toBe(
    "Left out: Gitmate.Fix in Repos",
  );
  document.body.replaceChildren();
  expect(await show(project([repo("web"), repo("gitmate", "x")]), true)).toContain(
    "Left out: Gitmate. The team is deployed without it.",
  );
  document.body.replaceChildren();
  expect(
    await show(project([repo("api", "x"), repo("gitmate", "y"), repo("web")]), true),
  ).toContain("Left out: Api, Gitmate. The team is deployed without them.");
});

it("says nothing can be deployed when no repo is usable", async () => {
  expect(await show(project([repo("api", "x"), repo("web", "y")]), true)).toContain(
    "None of this project's repos can be used here.",
  );
});

it("gives each repo's reason on the Fix in Repos link, keyboard focus included", async () => {
  await show(project([repo("gitmate", "not on this machine yet"), repo("web")]));
  const link = document.querySelector("a") as HTMLAnchorElement;
  expect(link.textContent).toBe("Fix in Repos");
  await act(async () => link.focus());
  expect(document.body.textContent).toContain("Gitmate: not on this machine yet");
});
