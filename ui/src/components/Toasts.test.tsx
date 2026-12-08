// @vitest-environment happy-dom
import { act } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { render } from "../test/dom";
import { type Toast, Toasts, useToast } from "./Toasts";

// A toast goes after 6.5 s, or after its own lifetime (a reply's, 3.5 s).

afterEach(() => vi.useRealTimers());

it("goes after its own lifetime, else after 6.5 s", async () => {
  let show: (t: Toast) => void = () => {};
  function Shows() {
    show = useToast();
    return null;
  }
  await render(
    <Toasts>
      <Shows />
    </Toasts>,
  );
  vi.useFakeTimers();
  const shown = () =>
    [...document.querySelectorAll('[role="status"] > div')].map((t) => t.textContent);
  act(() => {
    show({ title: "A reply", body: "", color: "var(--acc)", lifetime: 3500 });
    show({ title: "A request", body: "", color: "var(--attn)" });
  });
  expect(shown()).toHaveLength(2);
  act(() => vi.advanceTimersByTime(3500));
  expect(shown()).toEqual(["A request×"]);
  act(() => vi.advanceTimersByTime(3000));
  expect(shown()).toEqual([]);
});

it("stays while the pointer or the focus is on it, then counts its time again from the start", async () => {
  let show: (t: Toast) => void = () => {};
  function Shows() {
    show = useToast();
    return null;
  }
  await render(
    <Toasts>
      <Shows />
    </Toasts>,
  );
  vi.useFakeTimers();
  const toast = () => document.querySelector<HTMLElement>('[role="status"] > div');
  act(() => show({ title: "A reply", body: "", color: "var(--acc)", lifetime: 3500 }));
  // The pointer on it: it stays past its time.
  act(() => {
    toast()?.dispatchEvent(new PointerEvent("pointerover", { bubbles: true }));
  });
  act(() => vi.advanceTimersByTime(10000));
  expect(toast()).not.toBeNull();
  // Off it: its whole time again.
  act(() => {
    toast()?.dispatchEvent(
      new PointerEvent("pointerout", { bubbles: true, relatedTarget: document.body }),
    );
  });
  act(() => vi.advanceTimersByTime(3400));
  expect(toast()).not.toBeNull();
  // The focus in it, moving from its link to its ×: it stays.
  const [open, dismiss] = toast()?.querySelectorAll("button") ?? [];
  act(() => open.focus());
  act(() => dismiss.focus());
  act(() => vi.advanceTimersByTime(10000));
  expect(toast()).not.toBeNull();
  // The focus gone: its time again, and another toast coming doesn't restart it.
  act(() => dismiss.blur());
  act(() => vi.advanceTimersByTime(3000));
  act(() => show({ title: "A request", body: "", color: "var(--attn)" }));
  act(() => vi.advanceTimersByTime(500));
  expect([...document.querySelectorAll('[role="status"] > div')].map((t) => t.textContent)).toEqual(
    ["A request×"],
  );
});
