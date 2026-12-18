// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderToStaticMarkup } from "react-dom/server";
import { expect, it, vi } from "vitest";
import {
  ApiError,
  ClientContext,
  type ForemanClient,
  httpClient,
  type Project,
} from "../api/client";
import { alertText, button, click, field, render, type } from "../test/dom";
import { AddRepo } from "./AddRepo";

const project: Project = {
  id: "ledger",
  name: "Ledger",
  path: "/projects/ledger/hq",
  here: true,
  remote: "",
  files: "/projects/ledger/files",
  profile: "",
  agentProfiles: {},
  hidden: false,
  config: {
    description: "",
    checks: "",
    alwaysAskCeo: [],
    recursiveSubmodules: false,
    landingPrefixes: [],
  },
  repos: [],
  version: "",
  problems: [],
  source: "",
};

it("opens with Clone from a URL selected ahead of A folder", () => {
  const html = renderToStaticMarkup(
    <ClientContext.Provider value={httpClient("")}>
      <QueryClientProvider client={new QueryClient()}>
        <AddRepo project={project} onAdded={() => {}} />
      </QueryClientProvider>
    </ClientContext.Provider>,
  );

  expect(html).toMatch(
    /<button[^>]*aria-checked="true"[^>]*>Clone from a URL<\/button><button[^>]*aria-checked="false"[^>]*>A folder<\/button>/,
  );
  expect(html).toMatch(/<label[^>]*>URL<\/label>/);
});

it("clones from a URL under the name it suggests; a refusal shows until the URL changes", async () => {
  const cloneRepo = vi
    .fn()
    .mockRejectedValueOnce(new Error("git clone: repository not found"))
    .mockResolvedValueOnce(project);
  const client = { home: { cloneRepo } } as unknown as ForemanClient;
  const onAdded = vi.fn();
  await render(
    <ClientContext.Provider value={client}>
      <QueryClientProvider client={new QueryClient()}>
        <AddRepo project={project} onAdded={onAdded} />
      </QueryClientProvider>
    </ClientContext.Provider>,
  );

  // Nothing to clone without a URL.
  expect(button("Clone repo").disabled).toBe(true);

  await type(field("URL"), "git@github.com:me/ledger-apo.git");
  expect(field("Name").value).toBe("Ledger apo");
  await click(button("Clone repo"));
  expect(cloneRepo).toHaveBeenLastCalledWith(
    "ledger",
    "Ledger apo",
    "git@github.com:me/ledger-apo.git",
  );
  expect(alertText()).toBe("git clone: repository not found");

  // Fixing the URL clears the refusal, and the name follows it.
  await type(field("URL"), "git@github.com:me/ledger-api.git");
  expect(alertText()).toBeUndefined();
  expect(field("Name").value).toBe("Ledger api");

  await click(button("Clone repo"));
  expect(cloneRepo).toHaveBeenLastCalledWith(
    "ledger",
    "Ledger api",
    "git@github.com:me/ledger-api.git",
  );
  expect(onAdded).toHaveBeenCalledWith(project);
  // Ready for the next one.
  expect(field("URL").value).toBe("");
});

it("shows the server's refusal of the name under it, the focus kept there", async () => {
  // Go's case folding takes "ſtore" (long s) for "Store"; the form leaves that to the server.
  const shownAs = "Another repo shows as “Store” already: pick another name.";
  const cloneRepo = vi.fn().mockRejectedValue(new ApiError(shownAs, "EXISTS", "name"));
  await render(
    <ClientContext.Provider value={{ home: { cloneRepo } } as unknown as ForemanClient}>
      <QueryClientProvider client={new QueryClient()}>
        <AddRepo project={project} onAdded={() => {}} />
      </QueryClientProvider>
    </ClientContext.Provider>,
  );

  await type(field("URL"), "git@github.com:me/store.git");
  await type(field("Name"), "ſtore");
  await click(button("Clone repo"));
  const name = field("Name");
  expect(name.getAttribute("aria-invalid")).toBe("true");
  expect(document.getElementById(`${name.id}-refusal`)?.textContent).toBe(shownAs);
  expect(document.activeElement).toBe(name);
  expect(alertText()).toBeUndefined();
  expect(button("Clone repo").disabled).toBe(true);

  await type(field("Name"), "Storage");
  expect(name.getAttribute("aria-invalid")).toBeNull();
  expect(button("Clone repo").disabled).toBe(false);
});
