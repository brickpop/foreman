// @vitest-environment happy-dom
import { act } from "react";
import { expect, it } from "vitest";
import { render } from "../test/dom";
import { useDraggedWidth, type Widths } from "./widths";

// One width, read in two places (the Board's room and its sheet): set in one, both follow, and
// nothing else needs to re-render.

it("shares a dragged width between everything that shows it", async () => {
  const widths: Widths = { min: 100, max: 2000, start: 300, key: "test.shared" };
  let set: (px: number) => void = () => {};
  function Shown({ name }: { name: string }) {
    const w = useDraggedWidth(widths);
    if (name === "a") set = w.setWidth;
    return <span data-name={name}>{w.width}</span>;
  }
  await render(
    <>
      <Shown name="a" />
      <Shown name="b" />
    </>,
  );
  const shown = () => [...document.querySelectorAll("[data-name]")].map((e) => e.textContent);
  expect(shown()).toEqual(["300", "300"]);
  await act(() => set(420));
  expect(shown()).toEqual(["420", "420"]);
});
