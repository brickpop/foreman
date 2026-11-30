// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { expect, it, vi } from "vitest";
import type { ForemanClient, Project, Request } from "../../api/client";
import { ClientContext } from "../../api/client";
import type { Held } from "../../app/inbox";
import { Toasts } from "../../components/Toasts";
import { button, click, field, render, type } from "../../test/dom";
import { Inbox } from "./Inbox";

const shared = vi.hoisted(() => ({
  search: {} as { request?: string },
  answer: false,
  tree: {} as Record<string, unknown>,
  navigate: (() => {}) as (to: unknown) => void,
}));
vi.mock("./useProject", () => ({
  useProject: () => ({ id: "p", name: "P", repos: [] }) as unknown as Project,
}));
vi.mock("./ReviewTree", () => ({ useReviewTree: () => shared.tree }));
vi.mock("./Review", () => ({ Review: () => null }));
// The URL is /inbox throughout: navigating would change it.
vi.mock("@tanstack/react-router", () => ({
  useSearch: () => shared.search,
  useParams: () => ({}),
  useNavigate: () => (to: unknown) => shared.navigate(to),
  useRouterState: () => shared.answer,
}));

const question = (id: string, summary: string) =>
  ({
    id,
    kind: "question",
    projectId: "p",
    status: "open",
    summary,
    body: "",
    options: ["Yes", "No"],
    source: "agent",
    createdAt: "2026-11-30T10:00:00Z",
    reviewId: "",
    deploymentId: "",
    instanceId: "",
    links: [],
  }) as unknown as Request;

/** The Inbox's page, its preview held as ReviewTreeProvider holds it. */
function Page() {
  const [held, hold] = useState<Held>();
  shared.tree = { held, hold, preview: () => {}, id: "" };
  return <Inbox />;
}

it("previews the next question once the one previewed is answered, the URL staying /inbox", async () => {
  let open = [question("q1", "Ship it?"), question("q2", "Which separator?")];
  const resolve = vi.fn(async (id: string) => {
    open = open.filter((q) => q.id !== id);
  });
  const navigate = vi.fn();
  shared.navigate = navigate;
  const client = {
    requests: { list: async () => open, resolve },
    reviews: { list: async () => [] },
    home: { teams: async () => [], projects: async () => [] },
  } as unknown as ForemanClient;
  await render(
    (
      <ClientContext.Provider value={client}>
        <QueryClientProvider client={new QueryClient()}>
          <Toasts>
            <Page />
          </Toasts>
        </QueryClientProvider>
      </ClientContext.Provider>
    ) as ReactNode,
  );
  const shown = () => document.querySelector("[data-request]")?.getAttribute("data-request");
  expect(shown()).toBe("q1");
  await click(button("Yes"));
  expect(resolve).toHaveBeenCalledWith("q1", "Yes");
  await vi.waitFor(() => expect(shown()).toBe("q2"));
  expect(navigate).not.toHaveBeenCalled();
});

it("focuses a question's answer box when picked by the keyboard: its text field, else its first answer", async () => {
  const typed = question("q1", "Ship it?");
  const foremans = { ...question("q2", "Restart Tic?"), source: "foreman" } as Request;
  const client = {
    requests: { list: async () => [typed, foremans] },
    reviews: { list: async () => [] },
    home: { teams: async () => [], projects: async () => [] },
  } as unknown as ForemanClient;
  const page = () =>
    (
      <ClientContext.Provider value={client}>
        <QueryClientProvider client={new QueryClient()}>
          <Toasts>
            <Page />
          </Toasts>
        </QueryClientProvider>
      </ClientContext.Provider>
    ) as ReactNode;
  shared.answer = true;
  shared.search = { request: "q1" };
  await render(page());
  expect(document.activeElement?.getAttribute("placeholder")).toBe("Or type an answer…");
  document.body.replaceChildren();
  shared.search = { request: "q2" };
  await render(page());
  expect(document.activeElement?.textContent).toBe("Yes");
  shared.answer = false;
  shared.search = {};
});

it("starts afresh on another question picked: its own box, focused, nothing typed carried over", async () => {
  const client = {
    requests: {
      list: async () => [question("q1", "Ship it?"), question("q2", "Which separator?")],
    },
    reviews: { list: async () => [] },
    home: { teams: async () => [], projects: async () => [] },
  } as unknown as ForemanClient;
  const queries = new QueryClient();
  const page = () =>
    (
      <ClientContext.Provider value={client}>
        <QueryClientProvider client={queries}>
          <Toasts>
            <Page />
          </Toasts>
        </QueryClientProvider>
      </ClientContext.Provider>
    ) as ReactNode;
  shared.search = { request: "q1" };
  const { rerender } = await render(page());
  await type(field("Answer "), "Comma");
  shared.search = { request: "q2" };
  shared.answer = true;
  await rerender(page());
  const box = document.querySelector<HTMLInputElement>('[data-request="q2"] input');
  expect(document.activeElement).toBe(box);
  expect(box?.value).toBe("");
  shared.answer = false;
  shared.search = {};
});
