// @vitest-environment happy-dom
import { useState } from "react";
import { expect, it, vi } from "vitest";
import { button, click, render } from "../test/dom";
import { Confirm } from "./Overlays";

// The one confirm (wiki/product/features/app-shell.md#overlays): the keyboard on Cancel first; an
// action that answers later waits, then closes, or stays open saying why.

function Asking({ onConfirm }: { onConfirm: () => unknown }) {
  const [open, setOpen] = useState(true);
  return (
    <Confirm
      open={open}
      title="Delete it?"
      body="It goes for good."
      action="Delete"
      onConfirm={onConfirm}
      onClose={() => setOpen(false)}
    />
  );
}

const dialog = () => document.querySelector('[role="dialog"]');
const alert = () => document.querySelector('[role="alert"]');

it("starts on Cancel, and closes at once on an action done at once", async () => {
  const done = vi.fn();
  await render(<Asking onConfirm={done} />);
  expect(document.activeElement?.textContent).toBe("Cancel");
  await click(button("Delete"));
  expect(done).toHaveBeenCalled();
  expect(dialog()).toBeNull();
});

it("stays open with the reason when an action that answers later fails", async () => {
  await render(<Asking onConfirm={() => Promise.reject(new Error("Foreman is restarting"))} />);
  await click(button("Delete"));
  expect(dialog()).toBeTruthy();
  expect(alert()?.textContent).toBe("Foreman is restarting.");
});

it("says nothing more for an action that reports its own failure and answers (a settings save)", async () => {
  // As AgentsTab's save (settings/parts.tsx useSave): it toasts the failure, then resolves.
  const toast = vi.fn();
  await render(
    <Asking
      onConfirm={() => {
        toast("Settings not saved");
        return Promise.resolve(false);
      }}
    />,
  );
  await click(button("Delete"));
  expect(toast).toHaveBeenCalledTimes(1);
  expect(alert()).toBeNull();
  expect(dialog()).toBeNull();
});
