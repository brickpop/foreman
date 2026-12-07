// @vitest-environment happy-dom
import { expect, it } from "vitest";
import { render } from "../test/dom";
import { Drawer } from "./Overlays";
import { WidthHandle } from "./WidthHandle";

it("opens with the focus in the sheet, not on its width's edge", async () => {
  await render(
    <Drawer
      open
      onClose={() => {}}
      title="Card"
      width={460}
      edge={
        <WidthHandle
          widths={{ min: 460, max: 900, start: 460, key: "test.width" }}
          width={460}
          max={900}
          side="left"
          label="The card sheet's width"
          onWidth={() => {}}
        />
      }
    >
      <p>The card.</p>
    </Drawer>,
  );
  const focused = document.activeElement;
  expect(focused?.closest('[role="dialog"]')).not.toBeNull();
  expect(focused?.getAttribute("role")).not.toBe("separator");
});
