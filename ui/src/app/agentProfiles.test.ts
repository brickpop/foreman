import { describe, expect, it } from "vitest";
import type { Project } from "../api/client";
import { agentSwitch, cantRun, overrideOf, projectSwitch, whyNot } from "./agentProfiles";

it("says why a profile can't run", () => {
  expect(cantRun("codex", "missing")).toBe("codex isn’t on this machine");
  expect(cantRun("codex", "unsupported")).toBe("codex’s harness isn’t supported");
  expect(cantRun("codex", "not-connected")).toBe("codex isn’t connected");
  expect(cantRun("codex", "")).toBe("");
});

it("works out why a profile can't run here, judging harnesses only once they are known", () => {
  const profiles = [
    { name: "default", harness: "claude-code", connected: true },
    { name: "local", harness: "claude-code", connected: false },
    { name: "aider", harness: "aider", connected: true },
  ];
  const supported = ["claude-code", "codex"];
  expect(whyNot("default", profiles, supported)).toBe("");
  expect(whyNot("local", profiles, supported)).toBe("not-connected");
  expect(whyNot("aider", profiles, supported)).toBe("unsupported");
  expect(whyNot("gone", profiles, supported)).toBe("missing");
  expect(whyNot("aider", profiles)).toBe("");
});

it("finds an agent's override by team and agent, ignoring case, and none for another team", () => {
  const project = { agentProfiles: { Atlas: { Revy: "codex" } } } as unknown as Project;
  expect(overrideOf(project, "atlas", "revy")).toBe("codex");
  expect(overrideOf(project, "orion", "revy")).toBe("");
  expect(overrideOf({} as Project, "atlas", "revy")).toBe("");
});

describe("agentSwitch", () => {
  const revy = {
    name: "Revy",
    to: "codex",
    from: "default",
    cleared: false,
    newHarness: false,
    lead: false,
  };

  it("stops nothing when the profile it runs on stays: it only follows another", () => {
    expect(agentSwitch({ ...revy, to: "default", status: "running" })).toEqual({
      toast: "Revy stays on default, even if the project’s profile changes.",
    });
    expect(agentSwitch({ ...revy, to: "default", cleared: true, status: "running" })).toEqual({
      toast: "Revy follows the project’s profile again.",
    });
  });

  it("asks nothing for an agent that isn't up", () => {
    for (const status of ["asleep", "stopped"])
      expect(agentSwitch({ ...revy, status })).toEqual({
        toast: "Revy starts on codex the next time it’s needed.",
      });
  });

  it("asks first for an agent that is up, each clause only in its case", () => {
    const body = (status: string, more = {}) =>
      agentSwitch({ ...revy, status, ...more }).confirm?.body;
    expect(body("idle")).toBe("Revy stops now and starts on codex the next time it’s needed.");
    expect(body("queued", { newHarness: true })).toBe(
      "Revy stops now and starts on codex the next time it’s needed. It starts a fresh conversation.",
    );
    expect(body("running")).toBe(
      "Revy stops now and starts on codex the next time it’s needed. Its current turn is cut, and your lead is told.",
    );
    expect(body("awaiting", { lead: true })).toBe(
      "Revy stops now and starts on codex the next time it’s needed. The question it is waiting on in its terminal is closed.",
    );
    expect(agentSwitch({ ...revy, status: "starting" })).toMatchObject({
      confirm: { title: "Switch Revy to codex?" },
      toast: "Revy stopped. It starts on codex the next time it’s needed.",
    });
  });
});

describe("projectSwitch", () => {
  const base = { project: "Ledger", to: "codex", newHarness: false };
  const a = (status: string, more = {}) => ({ status, override: false, lead: false, ...more });

  it("asks nothing with no agent up on Project default, toasting only when a team is deployed", () => {
    expect(projectSwitch({ ...base, agents: [] })).toEqual({ toast: "" });
    expect(
      projectSwitch({ ...base, agents: [a("asleep"), a("running", { override: true })] }),
    ).toEqual({ toast: "Ledger’s agents start on codex the next time they’re needed." });
  });

  it("counts who switches, who stops, who is at work and who keeps their own", () => {
    const text = projectSwitch({
      ...base,
      newHarness: true,
      agents: [a("running"), a("awaiting"), a("idle"), a("asleep"), a("idle", { override: true })],
    });
    expect(text.confirm).toEqual({
      title: "Switch Ledger to codex?",
      body: "4 agents switch to codex. 3 are running now and stop. They start fresh conversations. 2 are at work: their current turns are cut, and your lead is told. 1 with its own profile keeps it.",
    });
    expect(text.toast).toBe("3 agents stopped. They start on codex the next time they’re needed.");
  });

  it("tells the lead only about others at work; the lead at work too restarts to read it", () => {
    const body = (...agents: ReturnType<typeof a>[]) =>
      projectSwitch({ ...base, agents }).confirm?.body;
    expect(body(a("running", { lead: true }), a("idle"))).toBe(
      "2 agents switch to codex. 2 are running now and stop. 1 is at work: its current turn is cut.",
    );
    expect(body(a("running", { lead: true }), a("awaiting"))).toBe(
      "2 agents switch to codex. 2 are running now and stop. 2 are at work: their current turns are cut, and your lead is told. Your lead restarts to read it.",
    );
    expect(projectSwitch({ ...base, agents: [a("running", { lead: true })] })).toEqual({
      confirm: {
        title: "Switch Ledger to codex?",
        body: "1 agent switches to codex. 1 is running now and stops. 1 is at work: its current turn is cut.",
      },
      toast: "1 agent stopped. It starts on codex the next time it’s needed.",
    });
  });
});
