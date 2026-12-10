import type { ReactNode, RefObject } from "react";
import { useDraggedWidth, type Widths } from "../../app/widths";
import { Drawer } from "../../components/Overlays";
import { WidthHandle } from "../../components/WidthHandle";

// The card sheet: a drawer on the right, over the page, its width dragged by its left edge. The
// board shows a card's entry in it (wiki/product/features/board.md#side-sheet), the Wiki a card's
// comments (wiki/product/features/wiki-reader.md). One width for both, kept in this browser.

// 460px, dragged wider up to what leaves the board 480px (the CEO, 2026-12-07). While it is open
// the board gets as much room on its right (the CEO, 2026-10-21), so any column can be scrolled
// out from under the sheet to sit beside it.
export const sheetWidths: Widths = {
  min: 460,
  max: Number.POSITIVE_INFINITY,
  start: 460,
  key: "foreman.cardSheetWidth",
};

/** The sheet's id, for what opens it (aria-controls). */
export const sheetId = "card-sheet";

/** The sheet's drawer and its dragged edge. It alone follows a drag, not what it holds. */
export function CardSheet({
  open,
  onClose,
  onResized,
  keepOpenOn,
  returnFocus,
  title,
  children,
}: {
  open: boolean;
  onClose: () => void;
  /** Its width is kept, after a drag or a key move. */
  onResized?: (px: number) => void;
  /** What a click may land on without closing it (Drawer). */
  keepOpenOn: string;
  /** Where the focus goes back when it closes (Drawer). */
  returnFocus?: RefObject<HTMLElement | null>;
  title: ReactNode;
  children: ReactNode;
}) {
  const { width, max, setWidth } = useDraggedWidth(sheetWidths);
  return (
    <Drawer
      open={open}
      onClose={onClose}
      width={width}
      id={sheetId}
      edge={
        <WidthHandle
          widths={sheetWidths}
          width={width}
          max={max}
          side="left"
          label="The card sheet's width"
          controls={sheetId}
          onWidth={setWidth}
          onKept={onResized}
        />
      }
      keepOpenOn={keepOpenOn}
      returnFocus={returnFocus}
      title={title}
    >
      {children}
    </Drawer>
  );
}
