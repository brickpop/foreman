// @vitest-environment happy-dom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { expect, it, vi } from "vitest";
import { ApiError, ClientContext, type ForemanClient, type Project } from "../../api/client";
import { button, click, field, render, type } from "../../test/dom";
import { ProjectNameField } from "./ProjectSettings";

async function show(setName: () => Promise<Project>) {
  const project = { id: "ledger", name: "", repos: [] } as unknown as Project;
  await render(
    <ClientContext.Provider value={{ home: { setName } } as unknown as ForemanClient}>
      <QueryClientProvider client={new QueryClient()}>
        <ProjectNameField project={project} />
      </QueryClientProvider>
    </ClientContext.Provider>,
  );
}

// The server decides whether another project already shows as the new name: its Unicode case
// folding takes "ſtore" (long s) for "Store", where JavaScript's lowercase doesn't.
it("shows the server's refusal of the name under it, read out, the focus kept there", async () => {
  const shownAs = "Another project shows as “ſtore” already: pick another name.";
  const setName = vi.fn(async () => {
    throw new ApiError(shownAs, "EXISTS", "name");
  });
  await show(setName);

  await type(field("Project name"), "ſtore");
  expect(field("Project name").getAttribute("aria-invalid")).toBeNull();
  await click(button("Save"));
  expect(setName).toHaveBeenCalledWith("ledger", "ſtore");
  const name = field("Project name");
  expect(name.getAttribute("aria-invalid")).toBe("true");
  const refusal = document.getElementById(name.getAttribute("aria-describedby") ?? "");
  expect(refusal?.textContent).toBe(shownAs);
  expect(refusal?.getAttribute("aria-live")).toBe("polite");
  expect(document.activeElement).toBe(name);
  expect(document.querySelector("[role=alert]")).toBeNull();
  expect(button("Save").disabled).toBe(true);

  // Other words clear it, and can be saved.
  await type(field("Project name"), "Storage");
  expect(document.body.textContent).not.toContain(shownAs);
  expect(button("Save").disabled).toBe(false);
});

it("shows any other error as an alert, and Save tries again as it is", async () => {
  const setName = vi.fn(async (): Promise<Project> => {
    throw new TypeError("Failed to fetch");
  });
  await show(setName);

  await type(field("Project name"), "Ledger books");
  await click(button("Save"));
  expect(document.querySelector("[role=alert]")?.textContent).toBe("Failed to fetch");
  expect(field("Project name").getAttribute("aria-invalid")).toBeNull();
  expect(button("Save").disabled).toBe(false);
  await click(button("Save"));
  expect(setName).toHaveBeenCalledTimes(2);
});
