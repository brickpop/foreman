// @vitest-environment happy-dom
import { describe, expect, it } from "vitest";
import { appLink } from "./appLinks";
import { router } from "./router";

// Which Foreman addresses in an agent's text are in-app links, where they go, and what their note
// says, against the app's own routes.

const own = "http://127.0.0.1:9999";
const names: Record<string, string> = { ledger: "Ledger", payroll: "Payroll app" };
const link = (href: string) =>
  appLink(href, { origin: own, project: "ledger", projectName: (id) => names[id] ?? id }, router);

describe("a topic's address", () => {
  it("names the topic, and the post it opens at, by plain numbers: ?topic=6, never quoted", () => {
    const at = router.buildLocation({
      to: "/projects/$project/topics",
      params: { project: "ledger" },
      search: { topic: 6 },
    });
    expect(at.href).toBe("/projects/ledger/topics?topic=6");
    // A reply's toast opens it at a post: a plain number too.
    const reply = router.buildLocation({
      to: "/projects/$project/topics",
      params: { project: "ledger" },
      search: { topic: 7, post: 41 },
    });
    expect(reply.href).toBe("/projects/ledger/topics?topic=7&post=41");
  });
});

describe("a Foreman address", () => {
  it("names the wiki entry or card it opens, with its project: what must exist for it to stand", () => {
    expect(link(`${own}/projects/payroll/wiki?entry=research%2Fx.md`)?.wiki).toEqual({
      project: "payroll",
      path: "research/x.md",
    });
    expect(link(`${own}/projects/ledger/board?card=backlog%2Fx.md`)?.wiki).toEqual({
      project: "ledger",
      path: "backlog/x.md",
    });
    // A page that opens no entry: nothing to check.
    for (const p of [
      "/projects/ledger/wiki",
      "/projects/ledger/board",
      "/projects/ledger/topics?topic=3",
    ])
      expect(link(own + p)?.wiki, p).toBeUndefined();
  });

  it("is a link only to a page a route matches in full, the Chief of Staff's refused", () => {
    for (const p of [
      "/",
      "/projects/ledger",
      "/projects/ledger/wiki",
      "/projects/ledger/repos/api",
      "/settings/teams/core",
    ])
      expect(link(own + p), p).toBeDefined();
    for (const p of [
      "/api/projects",
      "/ws/x",
      "/zzz",
      "/projects/ledger/nope",
      "/projects/ledger/wiki/extra",
      "/chief-of-staff",
      "/chief-of-staff?start=create-team",
    ])
      expect(link(own + p), p).toBeUndefined();
  });

  it("goes to its parsed path, the search its page reads and its hash", () => {
    expect(link(`${own}/projects/ledger/wiki?entry=research%2Fx.md&z=1#dates`)?.to).toBe(
      "/projects/ledger/wiki?entry=research%2Fx.md#dates",
    );
    expect(link(`${own}/projects/ledger/team?view=merged&x=y`)?.to).toBe(
      "/projects/ledger/team?view=merged",
    );
    expect(link(`${own}/projects/ledger/board?z=1`)?.to).toBe("/projects/ledger/board");
    expect(link(`${own}/projects/ledger/topics?topic=12&x=1`)?.to).toBe(
      "/projects/ledger/topics?topic=12",
    );
  });

  it("says where in the app's words: the section's label, and what the page opens", () => {
    const note = (p: string) => link(own + p)?.note;
    expect(note("/projects/ledger/wiki?entry=research%2Fx.md")).toBe("Wiki › research/x.md");
    expect(note("/projects/ledger/repos/api?branch=wt%2Fx&path=README.md&history=true")).toBe(
      "Repos › api › wt/x › README.md",
    );
    expect(note("/projects/ledger/inbox/rev-7")).toBe("Inbox › rev-7");
    // A topic's id is a number, and names the topic it opens; an old link's quoted one too.
    expect(note("/projects/ledger/topics?topic=12")).toBe("Topics › 12");
    expect(note("/projects/ledger/topics?topic=%2212%22")).toBe("Topics › 12");
    // A value that only sets how the page looks isn't named.
    expect(note("/projects/ledger/team?view=merged")).toBe("Team");
    expect(note("/projects/ledger")).toBe("Ledger");
    expect(note("/")).toBe("Home");
    expect(note("/settings/teams/core")).toBe("Settings › Teams › core");
  });

  it("names the project, by its name, when it isn't the one in view", () => {
    expect(link(`${own}/projects/payroll/board?card=backlog%2Fx.md`)?.note).toBe(
      "Payroll app › Board › backlog/x.md",
    );
  });

  it("shows hidden characters as codes", () => {
    expect(link(`${own}/projects/ledger/wiki?entry=a%E2%80%AEdm.exe`)?.note).toBe(
      "Wiki › a\\u202Edm.exe",
    );
  });

  it("keeps its page whole when cut, cutting the values in their middle", () => {
    const note = (p: string) => link(own + p)?.note ?? "";
    expect(
      note("/projects/ledger/wiki?entry=research/design/2026/winter/reviews/topics-ui-design.md"),
    ).toBe("Wiki › research/…/topics-ui-design.md");
    expect(
      note(`/projects/ledger/wiki?entry=research/${"a".repeat(30)}/b/${"c".repeat(40)}.md`),
    ).toBe(`Wiki › …/${"c".repeat(40)}.md`);
    const long = note(`/projects/ledger/wiki?entry=research/${"x".repeat(80)}.md`);
    expect(long).toBe(`Wiki › research/${"x".repeat(17)}…${"x".repeat(23)}.md`);
    expect(long).toHaveLength(60);
    // Audy (msg-661): a long branch can't push out the project or the page: it is cut first, then
    // the path.
    const repo = note(`/projects/payroll/repos/api?branch=wt/${"x".repeat(70)}&path=README.md`);
    expect(repo.startsWith("Payroll app › Repos › api › ")).toBe(true);
    expect(repo.endsWith(" › README.md")).toBe(true);
    expect(repo).toHaveLength(60);
  });

  it("names only what its page opens, never a value the page ignores (Audy, msg-645)", () => {
    const got = link(
      `${own}/projects/ledger/wiki?z=research/trusted-and-a-long-decoy-name-here.md&entry=evil.md`,
    );
    expect(got?.note).toBe("Wiki › evil.md");
    expect(got?.to).toBe("/projects/ledger/wiki?entry=evil.md");
  });

  it("isn't one for another origin, scheme or port, credentials, or a relative path", () => {
    for (const href of [
      "http://evil.example/projects/ledger/wiki",
      "https://127.0.0.1:9999/projects/ledger/wiki",
      "http://127.0.0.1:9998/projects/ledger/wiki",
      "http://x:y@127.0.0.1:9999/projects/ledger/wiki",
      "http://x@127.0.0.1:9999/projects/ledger/wiki",
      "javascript:alert(1)",
      "/projects/ledger/wiki",
      "data:text/html,hi",
    ])
      expect(link(href), href).toBeUndefined();
  });

  it("isn't one when a name in its path holds a slash: no project, repo or team id does", () => {
    // Audy (msg-645): it would read like a path elsewhere ("ledger/../../chief-of-staff › Wiki").
    expect(link(`${own}/projects/ledger%2F..%2F..%2Fchief-of-staff/wiki`)).toBeUndefined();
    expect(link(`${own}/projects/ledger/repos/a%2Fb`)).toBeUndefined();
  });
});
