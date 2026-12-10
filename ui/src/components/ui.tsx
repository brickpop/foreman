import * as ToggleGroup from "@radix-ui/react-toggle-group";
import * as Tooltip from "@radix-ui/react-tooltip";
import { type ComponentProps, type ReactElement, type ReactNode, useId, useState } from "react";
import { saysLead } from "../app/model";
import { CheckIcon, Chevron, CopyIcon } from "./icons";

// The design system's small building blocks (wiki/product/design/design-system.md):
// screens use these, never raw styles for the same thing.

const buttonVariants = {
  primary: "border border-acc bg-acc font-semibold text-accInk hover:brightness-105",
  outline:
    "border border-acc bg-transparent font-semibold text-accTx hover:bg-accSoft hover:text-tx",
  secondary: "border border-line2 bg-transparent font-medium text-tx2 hover:border-line3",
  raised: "border border-line2 bg-raised font-medium text-tx hover:border-line3",
  muted: "border border-line2 bg-transparent font-medium text-tx3 hover:border-line3",
  danger:
    "border border-line2 bg-transparent font-medium text-err hover:border-err hover:bg-err/10",
  ghost: "border border-transparent bg-transparent font-medium text-tx3 hover:text-tx2",
  small: "border border-line2 bg-transparent font-medium text-tx2 hover:border-line3",
  tiny: "border border-line2 bg-transparent text-tx3 hover:border-line3",
} as const;

// Every other variant has the standard size.
const buttonSizes: Partial<Record<keyof typeof buttonVariants, string>> = {
  small: "rounded-[6px] px-2.5 py-1 text-[12.5px]",
  // A view's main action, with its icon before the label.
  outline: "inline-flex items-center gap-2 rounded-[7px] px-4 py-2 text-[13px]",
  tiny: "rounded-[5px] px-2 py-0.5 text-xs",
};

export type ButtonProps = ComponentProps<"button"> & {
  variant?: keyof typeof buttonVariants;
  /** Its action is under way: a spinner before the label, and disabled meanwhile. */
  busy?: boolean;
};

/** A button's look: for a link that goes to a page but looks like a button (a Ctrl/Cmd or middle
 * click opens it in a new tab), add `!` to its text colour, as a link's own colour
 * (styles.css) wins over a plain one. */
export function buttonClass(variant: keyof typeof buttonVariants = "secondary"): string {
  const size = buttonSizes[variant] ?? "rounded-[7px] px-3.5 py-[7px] text-[13px]";
  return `${size} focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus ${buttonVariants[variant]}`;
}

/** A button; disabled is real (not focusable as an action, dimmed). */
export function Button({
  variant = "secondary",
  className = "",
  busy = false,
  disabled,
  children,
  ...props
}: ButtonProps) {
  return (
    <button
      type="button"
      disabled={disabled || busy}
      aria-busy={busy || undefined}
      className={`${buttonClass(variant)} disabled:opacity-45 ${busy ? "inline-flex items-center gap-2" : ""} ${className}`}
      {...props}
    >
      {busy && <Spinner className={variant === "tiny" ? "size-3" : undefined} />}
      {children}
    </button>
  );
}

/** Something under way, in the color of the text around it; 14px, unless a size is given (12px in
 * a Tiny button, so it is no taller than the text). */
export function Spinner({ className = "size-3.5" }: { className?: string }) {
  return (
    <span
      aria-hidden
      className={`inline-block ${className} shrink-0 animate-spin rounded-full border-2 border-current border-t-transparent`}
    />
  );
}

/** A card (Dashboard and Repos grids, Settings sections): a header band
 * holding its name and status or controls, over its body; no body while
 * collapsed. */
export function Card({
  head,
  opens = false,
  danger = false,
  children,
}: {
  head: ReactNode;
  /** Whether it opens something (its title link covering it): then it shows hover. */
  opens?: boolean;
  /** Irreversible actions inside: its border in --err. */
  danger?: boolean;
  children?: ReactNode;
}) {
  return (
    <article
      className={`relative flex min-w-0 flex-col overflow-hidden rounded-xl border bg-panel ${danger ? "border-err/50" : "border-line"} ${opens ? "hover:border-line3" : ""}`}
    >
      <header
        className={`flex min-h-[44px] items-center gap-2 bg-head px-4 py-2 ${children ? "border-b border-line" : ""}`}
      >
        {head}
      </header>
      {children && <div className="flex flex-1 flex-col gap-3 px-4 py-3.5">{children}</div>}
    </article>
  );
}

/** A group of settings (Settings, Project settings): a card titled in its
 * header band, its rows one under another, a line between them. A collapsible
 * one (reference text) starts closed. */
export function GroupCard({
  title,
  aside,
  collapsible = false,
  danger = false,
  children,
}: {
  title: string;
  /** Where its settings are kept or come from, after the title. */
  aside?: string;
  collapsible?: boolean;
  danger?: boolean;
  children: ReactNode;
}) {
  const [open, setOpen] = useState(!collapsible);
  const label = (
    <>
      {/* On --head: --tx and --tx2 only (design-system.md). A danger card says so by its border. */}
      <h2 className="m-0 text-[14px] font-semibold">{title}</h2>
      {aside && <span className="text-[12.5px] text-tx2">{aside}</span>}
    </>
  );
  return (
    <Card
      danger={danger}
      head={
        collapsible ? (
          <button
            type="button"
            aria-expanded={open}
            onClick={() => setOpen(!open)}
            className="-mx-4 -my-2 flex flex-1 items-center gap-2 self-stretch px-4 py-2 text-left"
          >
            <span className="text-tx4">
              <Chevron open={open} />
            </span>
            {label}
          </button>
        ) : (
          label
        )
      }
    >
      {open && (
        <div className="flex flex-col divide-y divide-line [&>*]:py-4 [&>*:first-child]:pt-0.5 [&>*:last-child]:pb-0.5">
          {children}
        </div>
      )}
    </Card>
  );
}

/** A status in a card's header: its dot and word on a tint of its color, the word in --tx
 * (--tx2 falls short of 4.5:1 on the tint in dark). */
export function StatusPill({ color, children }: { color: string; children: ReactNode }) {
  return (
    <span
      className="flex shrink-0 items-center gap-1.5 rounded-full px-2 py-0.5 text-[12px] text-tx"
      style={{ background: `color-mix(in srgb, ${color} 16%, transparent)` }}
    >
      <Dot color={color} />
      {children}
    </span>
  );
}

/** A card's title link covering the whole card; its other controls sit above it. */
export const cover = "after:absolute after:inset-0 after:rounded-xl after:content-['']";

/** What a form field's input takes from Field: its id, and its hint and
 * refusal as its description. */
export type FieldInput = {
  id: string;
  "aria-describedby"?: string;
  "aria-invalid"?: true;
};

/** A form field: its label, its input, then its hint and its refusal (in
 * --err), each linked to the input with aria-describedby, never inside the
 * label, so a screen reader names the field once and reads the hint after.
 * A refusal is read out as it appears. */
export function Field({
  label,
  hint,
  refusal,
  children,
}: {
  label: string;
  hint?: ReactNode;
  refusal?: string;
  children: (input: FieldInput) => ReactNode;
}) {
  const id = useId();
  const described = [hint && `${id}-hint`, refusal && `${id}-refusal`].filter(Boolean).join(" ");
  return (
    <div className="flex flex-col gap-1.5">
      <label htmlFor={id} className={labelText}>
        {label}
      </label>
      {children({
        id,
        "aria-describedby": described || undefined,
        "aria-invalid": refusal ? true : undefined,
      })}
      {hint && (
        <span id={`${id}-hint`} className={hintText}>
          {hint}
        </span>
      )}
      {/* Always there, so a refusal that appears is read out (a live region added with its
          text isn't); empty, it takes no room. */}
      <span
        id={`${id}-refusal`}
        aria-live="polite"
        className="text-[12.5px] text-err [overflow-wrap:anywhere] empty:hidden"
      >
        {refusal}
      </span>
    </div>
  );
}

/** A server error that isn't about one field (git's message, a refusal of the whole request,
 * the network), over the form's button. Read out when it appears. */
export function ServerError({ error }: { error?: Error | null }) {
  if (!error) return null;
  return (
    <p role="alert" className="m-0 text-[13px] text-err">
      {error.message}
    </p>
  );
}

/** A form's label, over a field or a choice. */
const labelText = "text-[13px] font-medium text-tx4";

/** A form's hint text, under a field or a choice. */
const hintText = "text-[12.5px] text-tx4 [overflow-wrap:anywhere]";

/** One choice of a segmented control (board switcher, theme…). */
export function Segmented<T extends string>({
  options,
  value,
  onChange,
  label,
  field,
}: {
  options: { value: T; label: ReactNode; disabled?: boolean }[];
  value: T;
  onChange: (value: T) => void;
  label: string;
  /** Its id and description, inside a Field. */
  field?: FieldInput;
}) {
  return (
    <ToggleGroup.Root
      {...field}
      type="single"
      value={value}
      onValueChange={(v) => v && onChange(v as T)}
      aria-label={label}
      className="inline-flex gap-1"
    >
      {options.map((o) => (
        <ToggleGroup.Item
          key={o.value}
          value={o.value}
          disabled={o.disabled}
          className={segment(o.value === value)}
        >
          {o.label}
        </ToggleGroup.Item>
      ))}
    </ToggleGroup.Root>
  );
}

function segment(on: boolean) {
  return `rounded-[6px] border px-3 py-1 text-[13px] focus-visible:outline-2 focus-visible:outline-focus disabled:opacity-45 ${
    on
      ? "border-transparent bg-accSoft font-medium text-tx"
      : "border-transparent bg-transparent text-tx3 hover:text-tx2"
  }`;
}

const kindColors: Record<string, string> = {
  approval: "text-attnTx border-attnTx",
  question: "text-info border-info",
  review: "text-ok border-ok",
  blocked: "text-err border-err",
  finding: "text-team border-team",
};

/** A request's kind (Approval, Question, Review, Blocked, Finding). */
export function KindChip({ kind }: { kind: string }) {
  return (
    <span
      className={`whitespace-nowrap rounded-[4px] border px-1.5 py-px font-mono text-[10.5px] font-semibold uppercase tracking-[.05em] ${kindColors[kind] ?? "text-tx3 border-line2"}`}
    >
      {kind}
    </span>
  );
}

/** A small dot: an instance status, or a "needs you" / "changed" mark. */
export function Dot({
  status,
  color,
  size = 7,
  title,
  breathe = false,
}: {
  status?: string;
  color?: string;
  size?: number;
  title?: string;
  /** Fades out and back while its agent works (the `breathe` utility, styles.css). */
  breathe?: boolean;
}) {
  const style = status ? dotStyle(status) : { background: color ?? "var(--attn)" };
  return (
    <span
      className={`inline-block shrink-0 rounded-full ${breathe ? "breathe" : ""}`}
      style={{ width: size, height: size, ...style }}
      title={title}
    />
  );
}

/** The "lead" tag beside a lead's name; none when the name says it already. */
export function LeadTag({ name }: { name: string }) {
  if (saysLead(name)) return null;
  return (
    <span className="rounded-[4px] border border-accLine px-[5px] text-[11.5px] text-accTx">
      lead
    </span>
  );
}

/** A panel: request panels, lists. */
export function Panel({ children, className = "" }: { children: ReactNode; className?: string }) {
  return (
    <div className={`overflow-hidden rounded-xl border border-line bg-panel ${className}`}>
      {children}
    </div>
  );
}

/** Where data is still on its way: faint bars pulsing in a panel, in place of
 * the content (never its empty state, which would read as "there's none"). */
export function Loading({ rows = 3, className = "" }: { rows?: number; className?: string }) {
  return (
    <div
      role="status"
      aria-label="Loading"
      className={`flex flex-col gap-3 rounded-xl border border-line bg-panel px-4 py-4 ${className}`}
    >
      {Array.from({ length: rows }, (_, i) => (
        <span
          // biome-ignore lint/suspicious/noArrayIndexKey: placeholder bars, all alike
          key={i}
          className="h-3 rounded bg-hover motion-safe:animate-pulse"
          style={{ width: `${[72, 56, 64][i % 3]}%` }}
        />
      ))}
    </div>
  );
}

/** A dashed card that adds one more (a project, a team, a repo): its title and a line
 * under it, centered. */
export function AddCard({ onClick, children }: { onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="flex min-h-[132px] flex-col items-center justify-center gap-1 rounded-xl border border-dashed border-line2 px-4 py-3.5 text-center text-[13px] text-tx4 hover:border-line3 hover:text-tx3"
    >
      {children}
    </button>
  );
}

/** An empty state: a card a shade raised, centered, with an icon, a title and the way out
 * when it has them. */
export function Empty({
  icon,
  title,
  action,
  children,
}: {
  /** In a soft accent circle above the rest. */
  icon?: ReactNode;
  title?: string;
  /** Under the text: the way out (Deploy a team). */
  action?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <div className="flex flex-col items-center gap-1.5 rounded-xl border border-line bg-linear-to-b from-raised to-panel px-6 py-8 text-center">
      {icon && (
        <span className="mb-1.5 grid size-10 place-items-center rounded-full bg-accSoft text-accTx">
          {icon}
        </span>
      )}
      {title && <h2 className="m-0 text-[15px] font-semibold text-tx">{title}</h2>}
      {children && <div className="text-[13.5px] text-tx2">{children}</div>}
      {action && <div className="mt-3">{action}</div>}
    </div>
  );
}

/** A section label ("Projects", "Needs you"). */
/** A small label over a group inside a section (a review's repo in its tree). */
export function SectionLabel({ children }: { children: ReactNode }) {
  return <div className="text-[13px] font-medium text-tx4">{children}</div>;
}

/** A page section's title (Needs you, Projects, In flight), with how many it
 * holds when that helps. */
export function SectionTitle({ children, count }: { children: ReactNode; count?: number }) {
  return (
    <h2 className="m-0 flex items-baseline gap-2 text-[15px] font-semibold text-tx">
      {children}
      {count !== undefined && <span className="text-[13px] font-normal text-tx4">{count}</span>}
    </h2>
  );
}

/** A page's H1, with its subtitle. */
export function PageTitle({ title, subtitle }: { title: ReactNode; subtitle?: ReactNode }) {
  return (
    <header className="flex flex-col gap-1.5">
      <h1 className="text-[30px] font-semibold tracking-[-0.02em]">{title}</h1>
      {subtitle && <p className="text-[15px] text-tx3">{subtitle}</p>}
    </header>
  );
}

/** An on/off switch: saves at once, unlike a form checkbox. */
export function Switch({
  checked,
  onChange,
  label,
}: {
  checked: boolean;
  onChange: (on: boolean) => void;
  label: string;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      onClick={() => onChange(!checked)}
      className={`relative h-5 w-[34px] shrink-0 rounded-[10px] transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus ${
        checked ? "bg-acc" : "bg-line3"
      }`}
    >
      <span
        className={`absolute top-0.5 size-4 rounded-full bg-white transition-[left] duration-150 ${
          checked ? "left-4" : "left-0.5"
        }`}
      />
    </button>
  );
}

/** The status color of an instance (wiki/product/design/design-system.md#status-colors). */
export function statusColor(status: string): string {
  switch (status) {
    case "running":
      return "var(--ok)";
    case "awaiting":
      return "var(--attn)";
    case "done":
      return "var(--info)";
    case "starting":
      return "var(--team)";
    case "stopped":
      return "var(--err)";
    default:
      return "var(--tx4)"; // idle, queued, asleep
  }
}

/** A status dot's fill: queued is a dashed outline and asleep a plain one, so they
 * read differently from idle. */
export function dotStyle(status: string): { background: string; border?: string } {
  if (status === "queued") return { background: "var(--bg)", border: "1.5px dashed var(--tx4)" };
  if (status === "asleep") return { background: "var(--bg)", border: "1.5px solid var(--tx4)" };
  return { background: statusColor(status) };
}

/** An icon button that copies text (read when clicked) to the clipboard: a
 * check, then the icon again, says it took. The clipboard needs a secure page
 * (localhost or https), so elsewhere it says it couldn't. Its icon says what
 * it copies when two sit together (a folder's path beside a name). */
export function CopyButton({
  text,
  label,
  className = "size-6",
  icon = <CopyIcon />,
  children,
}: {
  text: () => string;
  label: string;
  className?: string;
  icon?: ReactNode;
  /** Shown before the icon, as it is: the branch name, say. */
  children?: ReactNode;
}) {
  const [shown, setShown] = useState<"copied" | "failed" | null>(null);
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text());
      setShown("copied");
    } catch {
      setShown("failed");
    }
    setTimeout(() => setShown(null), 1500);
  };
  const said = shown === "copied" ? "Copied" : shown === "failed" ? "Couldn't copy" : label;
  return (
    <button
      type="button"
      onClick={copy}
      aria-label={said}
      title={said}
      className={`inline-flex shrink-0 items-center justify-center rounded-md text-tx3 hover:bg-hover hover:text-tx ${className}`}
    >
      {children}
      {shown === "copied" ? <CheckIcon /> : icon}
    </button>
  );
}

/** The app's tooltip: text by an element, shown at once on hover and on keyboard focus, gone as
 * the pointer leaves (screen readers hear it as the element's description). Its child must
 * take a ref and props (a button, a link, a span). */
export function Tip({
  text,
  children,
  side = "top",
  sideOffset = 4,
  className = "",
}: {
  text: string;
  children: ReactElement;
  side?: "top" | "right" | "bottom" | "left";
  sideOffset?: number;
  /** More classes for the tooltip itself, e.g. to hide it where a name already shows. */
  className?: string;
}) {
  return (
    <Tooltip.Provider delayDuration={0} disableHoverableContent>
      <Tooltip.Root>
        <Tooltip.Trigger asChild>{children}</Tooltip.Trigger>
        <Tooltip.Portal>
          <Tooltip.Content
            side={side}
            sideOffset={sideOffset}
            className={`z-50 max-w-80 rounded-md border border-line2 bg-panel px-2 py-1 text-[12px] text-tx shadow-overlay ${className}`}
          >
            {text}
          </Tooltip.Content>
        </Tooltip.Portal>
      </Tooltip.Root>
    </Tooltip.Provider>
  );
}

/** Over a drop target while files are dragged over it (a Session's agent area):
 * a dashed accent border on the accent's tint, the target still showing under it, and the line
 * on an opaque pill, so the terminal's text never shows through the words (Dessy). */
export function DropHint() {
  return (
    <div className="pointer-events-none absolute inset-0 grid place-items-center rounded-lg border-2 border-dashed border-accTx bg-accSoft">
      <span className="rounded-lg border border-line2 bg-panel px-3 py-1.5 text-[13px] font-medium text-tx">
        Drop to add the image
      </span>
    </div>
  );
}

/** A side list row's mark, in a column on its left by the title's first line (`className` sets the
 * title's size, so the column is one of its lines high): filled when the row is for the CEO
 * (unread, needs you), else a ring, so every row has one and every title starts at the same place
 * (the CEO and Dessy, 2026-12-09). The smallest clearly noticeable size (the CEO, 2026-12-10): 10px
 * (Dessy, on screen), its ring 1.5px, as 2px read heavy (the CEO, 2026-12-10), and 2px more room
 * before the title than the row's gap: titles start 28px in (ShowMore). The filled dot is the
 * ring's colour throughout, so the ring's width doesn't change it. */
export function RowDot({ filled, className }: { filled: boolean; className: string }) {
  return (
    <span
      aria-hidden="true"
      className={`mr-0.5 flex h-[1lh] w-2.5 shrink-0 items-center ${className}`}
    >
      <span
        className={`size-2.5 rounded-full border-[1.5px] border-accTx ${filled ? "bg-accTx" : ""}`}
      />
    </span>
  );
}

/** A list's last row while some of it is hidden, showing the rest: in the accent, so it is
 * noticed, with room above it (the CEO, 2026-12-09). The Inbox's Done, Topics' sections. */
export function ShowMore({ onClick, children }: { onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      onClick={onClick}
      // Starts where the rows' titles start (28px): the row's padding (8), the dot's column and
      // its room (12), the row's gap (8).
      className="mt-2 flex h-7 items-center rounded-md pr-2 pl-7 text-left text-[12.5px] font-medium text-accTx outline-none hover:text-tx focus-visible:outline-2 focus-visible:outline-focus"
    >
      {children}
    </button>
  );
}

/** A list's section title, as a divider: in the accent, a thin rule filling the row, then its
 * count on the right on the accent's tint (the CEO, 2026-11-30 and 2026-12-09). The Inbox's and
 * Topics' lists, Keyboard's groups. */
export function DividerTitle({ count, children }: { count?: number; children: ReactNode }) {
  return (
    <h2 className="m-0 flex items-center gap-1.5 px-2 pt-4 pb-1 text-[11px] font-semibold uppercase tracking-wide text-accTx">
      {children}
      <span aria-hidden="true" className="ml-1 h-px flex-1 bg-line" />
      {/* On the right, after the rule, on the accent's tint (the CEO, 2026-12-09). */}
      {count !== undefined && <CountChip accent>{count}</CountChip>}
    </h2>
  );
}

/** A count in a small chip: neutral, as a section's (Inbox), or on the accent's tint, as Pull's
 * and Push's commits. Its digits are --tx2 or --tx: 4.5:1 or more in either theme
 * (styles.test.ts), where the accent's own text on its tint isn't. */
export function CountChip({
  accent = false,
  className = "",
  ...props
}: ComponentProps<"span"> & { accent?: boolean }) {
  return (
    <span
      className={`rounded-[9px] px-1.5 font-mono text-[11px] leading-[16px] font-semibold ${accent ? "bg-accSoft text-tx" : "bg-raised text-tx2"} ${className}`}
      {...props}
    />
  );
}
