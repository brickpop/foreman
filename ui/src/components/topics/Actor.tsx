import { Link } from "@tanstack/react-router";
import type { ComponentProps, ReactNode } from "react";
import { instanceStatusLabel } from "../../app/model";
import { sessionOf } from "../../app/project";
import type { Accent } from "../../app/theme";
import { Dot } from "../ui";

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

/** How the topic page names an actor, the one style for every name (the CEO, 2026-12-10): an
 * agent's (Agent) and the CEO's `You`. */
export const actorNameStyle = "text-[14px] font-semibold";

/** An agent as the topic page names it, one way everywhere (the CEO, 2026-12-10): its name, 14px
 * semibold (AgentName: in its colour, opening its Session), then its status dot, the status said
 * to screen readers. No `@`. The post's author, whom a post asks, the people under the bar, a
 * tag's Waiting on. inText (inside a sentence, a tag's line): the line's colour, and the status
 * left to the dot's tooltip, so the sentence is heard whole. */
export function Agent({
  instance,
  hue,
  linked,
  inText,
  status,
  children,
}: {
  instance: string;
  hue?: Accent;
  linked: boolean;
  inText?: boolean;
  /** Its status now (app/topics agentStatus). */
  status: string;
  children: ReactNode;
}) {
  return (
    <span className="inline-flex items-baseline gap-1.5">
      <AgentName
        instance={instance}
        hue={hue}
        linked={linked}
        inText={inText}
        className={actorNameStyle}
      >
        {children}
      </AgentName>
      <span className="self-center">
        <Dot status={status} title={instanceStatusLabel(status)} breathe={status === "running"} />
      </span>
      {!inText && <span className="sr-only">, {instanceStatusLabel(status)}</span>}
    </span>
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
