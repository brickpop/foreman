// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { expect, it, vi } from "vitest";
import { ApiError, ClientContext, type ForemanClient, type Project } from "../api/client";
import { alertText, button, click, field, render, type } from "../test/dom";
import { NewProject } from "./NewProject";

const navigate = vi.fn();
vi.mock("@tanstack/react-router", async (actual) => ({
  ...(await actual<typeof import("@tanstack/react-router")>()),
  useNavigate: () => navigate,
}));

it("creates the project from its name; a refusal of the whole request shows until the name changes", async () => {
  const newProject = vi
    .fn()
    .mockRejectedValueOnce(new Error("a project big-ledger exists"))
    .mockResolvedValueOnce({ project: { id: "big-ledger-2" } as Project, created: true });
  const client = { home: { newProject } } as unknown as ForemanClient;
  const onClose = vi.fn();
  await render(
    <ClientContext.Provider value={client}>
      <QueryClientProvider client={new QueryClient()}>
        <NewProject onClose={onClose} />
      </QueryClientProvider>
    </ClientContext.Provider>,
  );

  // Nothing to create without a name.
  expect(button("Create project").disabled).toBe(true);

  await type(field("Project name"), "Big Ledger");
  button("Create project").focus();
  await click(button("Create project"));
  expect(newProject).toHaveBeenLastCalledWith("big-ledger", "Big Ledger", undefined);
  expect(alertText()).toBe("a project big-ledger exists");
  // Not a refusal of the name: the focus stays where it was.
  expect(document.activeElement).toBe(button("Create project"));
  expect(onClose).not.toHaveBeenCalled();

  // Typing again clears the refusal.
  await type(field("Project name"), "Big Ledger 2");
  expect(alertText()).toBeUndefined();

  await click(button("Create project"));
  expect(newProject).toHaveBeenLastCalledWith("big-ledger-2", "Big Ledger 2", undefined);
  expect(onClose).toHaveBeenCalled();
  expect(navigate).toHaveBeenCalledWith({
    to: "/projects/$project/repos",
    params: { project: "big-ledger-2" },
  });
});

it("shows a refusal of the name under it, by id or name, the focus kept there", async () => {
  const id = "Another project has the id ledger already: pick another name.";
  const newProject = vi.fn().mockRejectedValue(new ApiError(id, "EXISTS", "id"));
  await render(
    <ClientContext.Provider value={{ home: { newProject } } as unknown as ForemanClient}>
      <QueryClientProvider client={new QueryClient()}>
        <NewProject onClose={() => {}} />
      </QueryClientProvider>
    </ClientContext.Provider>,
  );
  await type(field("Project name"), "Ledger");
  await click(button("Create project"));
  const name = field("Project name");
  expect(name.getAttribute("aria-invalid")).toBe("true");
  expect(document.getElementById(`${name.id}-refusal`)?.textContent).toBe(id);
  expect(document.activeElement).toBe(name);
  expect(alertText()).toBeUndefined();
  expect(button("Create project").disabled).toBe(true);
  await type(field("Project name"), "Ledger books");
  expect(button("Create project").disabled).toBe(false);
});
