import {
  isMac,
  keyParts,
  keySpoken,
  type ShortcutId,
  shortcutGroups,
  shortcuts,
} from "../../app/shortcuts";
import { DividerTitle } from "../../components/ui";

/** Settings → Keyboard (spec/keyboard-shortcuts.md): Foreman's shortcuts, read from the one list
 * (app/shortcuts), with this computer's keys only. */
export function KeyboardTab({ mac = isMac }: { mac?: boolean }) {
  return (
    <section aria-labelledby="keyboard-title" className="flex max-w-[560px] flex-col">
      <h2 id="keyboard-title" className="m-0 text-[15px] font-semibold">
        Keyboard shortcuts
      </h2>
      <p className="m-0 mt-1 text-[13px] text-tx3">
        These work on this computer.{" "}
        {mac
          ? "Shortcuts with ⌘ use Ctrl on Windows and Linux."
          : "Shortcuts with Ctrl use ⌘ on a Mac."}
      </p>
      {shortcutGroups.map((g) => (
        <div key={g.group}>
          <DividerTitle>{g.title}</DividerTitle>
          <ul className="m-0 list-none p-0">
            {shortcuts
              .filter((s) => s.group === g.group)
              .map((s) => (
                <li
                  key={s.id}
                  className="flex min-h-9 items-center justify-between gap-x-4 px-2 py-1 text-[13px] text-tx max-[480px]:flex-col max-[480px]:items-start"
                >
                  {s.label}
                  <KeyChips id={s.id} mac={mac} />
                </li>
              ))}
          </ul>
        </div>
      ))}
    </section>
  );
}

/** A shortcut's keys, a chip each, heard as words ("Command Option Down arrow"). */
function KeyChips({ id, mac }: { id: ShortcutId; mac: boolean }) {
  const { keys, back, click } = keyParts(id, mac);
  return (
    <span className="flex shrink-0 items-center gap-1 text-[12px] text-tx3">
      <span className="sr-only">{keySpoken(id, mac)}</span>
      <span aria-hidden="true" className="flex items-center gap-1">
        {keys.map((k, i) => (
          <span key={k} className="flex items-center gap-1">
            {/* Off a Mac, words joined by +: Ctrl+Alt+↓. */}
            {i > 0 && !mac && "+"}
            <Kbd>{k}</Kbd>
          </span>
        ))}
        {click && " + click"}
        {back && (
          <>
            {" / "}
            <Kbd>{back}</Kbd>
          </>
        )}
      </span>
    </span>
  );
}

function Kbd({ children }: { children: string }) {
  return (
    <kbd className="rounded-[4px] border border-line2 bg-raised px-1.5 font-mono text-[12px] text-tx2">
      {children}
    </kbd>
  );
}
