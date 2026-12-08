import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useRef,
  useState,
} from "react";

// In-app toasts (wiki/product/features/app-shell.md#toasts): top right,
// dismissed after 6.5 s (or the toast's own lifetime, counted again from the start once the
// pointer and the focus have left it: it never goes while either is on it), on click (which goes where the toast is about), or
// with its × (which goes nowhere).

export type Toast = {
  title: string;
  body: string;
  /** The dot's color (a token). */
  color: string;
  /** Where a click goes. */
  onOpen?: () => void;
  /** How long it stays up, in ms: 6.5 s unless it says. */
  lifetime?: number;
};

type Shown = Toast & { id: number };

const ToastContext = createContext<(t: Toast) => void>(() => {});

/** Shows a toast. */
export function useToast(): (t: Toast) => void {
  return useContext(ToastContext);
}

const lifetime = 6500;

export function Toasts({ children }: { children: ReactNode }) {
  const [shown, setShown] = useState<Shown[]>([]);
  const dismiss = useCallback(
    (id: number) => setShown((all) => all.filter((t) => t.id !== id)),
    [],
  );
  const show = useCallback((t: Toast) => {
    const id = Date.now() + Math.random();
    setShown((all) => [...all, { ...t, id }]);
  }, []);
  return (
    <ToastContext.Provider value={show}>
      {children}
      <div
        // pointer-events-auto: an open dialog turns pointer events off everywhere else.
        // Below the project's bar, never over its buttons (the CEO, 2026-11-28).
        className="pointer-events-auto fixed top-[calc(var(--barH)+10px)] right-5 z-[60] flex w-80 flex-col gap-2"
        aria-live="polite"
        role="status"
      >
        {shown.map((t) => (
          <ToastView key={t.id} toast={t} onDismiss={() => dismiss(t.id)} />
        ))}
      </div>
    </ToastContext.Provider>
  );
}

/** One toast. Its time runs only while neither the pointer nor the focus is on it (Dessy, WCAG
 * 2.2.1: a short toast must stay while it is being read or reached), each time from the start. */
function ToastView({ toast: t, onDismiss }: { toast: Shown; onDismiss: () => void }) {
  const [pointer, setPointer] = useState(false);
  const [focus, setFocus] = useState(false);
  const held = pointer || focus;
  // The latest, so another toast coming (a new callback) doesn't restart this one's time.
  const dismiss = useRef(onDismiss);
  dismiss.current = onDismiss;
  useEffect(() => {
    if (held) return;
    const timer = setTimeout(() => dismiss.current(), t.lifetime ?? lifetime);
    return () => clearTimeout(timer);
  }, [held, t.lifetime]);
  return (
    // biome-ignore lint/a11y/noStaticElementInteractions: the handlers only pause its time; its buttons are the controls
    <div
      onPointerEnter={() => setPointer(true)}
      onPointerLeave={() => setPointer(false)}
      onFocus={() => setFocus(true)}
      // Moving between its two buttons keeps it held.
      onBlur={(e) => setFocus(e.currentTarget.contains(e.relatedTarget as Node | null))}
      className="flex items-start rounded-[10px] border border-line3 bg-panel shadow-overlay"
    >
      <button
        type="button"
        onClick={() => {
          onDismiss();
          t.onOpen?.();
        }}
        className="flex min-w-0 flex-1 gap-2.5 py-3 pl-3.5 text-left"
      >
        <span className="mt-1.5 size-2 shrink-0 rounded-full" style={{ background: t.color }} />
        <span className="flex min-w-0 flex-col gap-0.5">
          {/* Two lines each at most: a long title or line can't grow it past the screen. */}
          <span className="line-clamp-2 text-[13.5px] font-semibold">{t.title}</span>
          <span className="line-clamp-2 text-[13px] leading-[1.4] whitespace-pre-line text-tx2">
            {t.body}
          </span>
        </span>
      </button>
      {/* Dismisses without going anywhere. */}
      <button
        type="button"
        aria-label="Dismiss"
        onClick={onDismiss}
        className="px-3 py-2.5 text-[16px] leading-none text-tx4 hover:text-tx"
      >
        ×
      </button>
    </div>
  );
}
