import { Link } from "@tanstack/react-router";
import type { ComponentProps, ReactNode } from "react";
import { sessionOf } from "../../app/project";
import type { Accent } from "../../app/theme";

// Who writes and is tagged in topics, in their own colour (app/topics actorHue), the same on every
// element: the avatar, the name, the chips. data-accent scopes the hue tokens (styles.css), whose
// text on its tint is contrast-tested; with no hue (the CEO) they are the app accent's.

/** A round avatar with a name's first letter, on the actor's tint. */
export function Avatar({ hue, name }: { hue?: Accent; name: string }) {
  return (
    <span
      aria-hidden="true"
      data-accent={hue}
      className="grid size-7 shrink-0 place-items-center rounded-full bg-hueBox text-[12.5px] font-semibold text-hueBoxTx"
    >
      {name.slice(0, 1).toUpperCase()}
    </span>
  );
}

/** An actor's name, as text in its colour. */
export function ActorName({
  hue,
  className = "",
  ...props
}: ComponentProps<"span"> & { hue?: Accent }) {
  return <span data-accent={hue} className={`text-hueBoxTx ${className}`} {...props} />;
}

/** An agent's name in its colour, opening its Session, wherever a topic shows it (the CEO,
 * 2026-12-09). Not linked, a label: an earlier team's agent, which has no session now, or a name
 * out of sight (a grouped post's header), which would be a Tab stop nobody sees. inText: inside a
 * line of its own colour (a tag's Waiting on), it keeps that colour and is always underlined
 * (Dessy, 2026-12-09). */
export function AgentName({
  instance,
  hue,
  linked,
  inText = false,
  className = "",
  children,
}: {
  instance: string;
  hue?: Accent;
  linked: boolean;
  inText?: boolean;
  className?: string;
  children: ReactNode;
}) {
  if (!linked)
    return inText ? (
      <span className={className}>{children}</span>
    ) : (
      <ActorName hue={hue} className={className}>
        {children}
      </ActorName>
    );
  return (
    <Link
      {...sessionOf(instance)}
      data-accent={inText ? undefined : hue}
      className={`${className} ${inText ? "!text-current underline underline-offset-2" : "!text-hueBoxTx hover:underline"} focus-visible:outline-focus`}
    >
      {children}
    </Link>
  );
}

/** An actor as a chip, on its tint: the topic's people, the composer's To. */
export function actorChip(on: boolean): string {
  return `inline-flex items-center gap-1 rounded-full border px-2 leading-[22px] text-[12.5px] font-semibold ${
    on
      ? "border-transparent bg-hueBox text-hueBoxTx"
      : "border-dashed border-line3 text-tx3 hover:border-solid hover:text-tx"
  }`;
}
