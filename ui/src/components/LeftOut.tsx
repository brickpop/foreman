import { Link } from "@tanstack/react-router";
import type { Project } from "../api/client";
import type { leftOut } from "../app/deploy";
import { Tip } from "./ui";

/** The repos a deploy leaves out (app/deploy.ts leftOut), in one short line: their names, each
 * one's reason in the tooltip of the way to fix them, in Repos (on keyboard focus too). In the
 * Deploy dialog (`deploying`) it also says what Deploy does without them, or that nothing can be
 * deployed. */
export function LeftOut({
  project,
  out,
  deploying = false,
  onFix,
  className = "",
}: {
  project: Project;
  out: NonNullable<ReturnType<typeof leftOut>>;
  deploying?: boolean;
  /** Following the link: the dialog closes. */
  onFix?: () => void;
  className?: string;
}) {
  const line =
    deploying && out.all
      ? "None of this project's repos can be used here."
      : `Left out: ${out.names.join(", ")}.${deploying ? ` The team is deployed without ${out.names.length === 1 ? "it" : "them"}.` : ""}`;
  return (
    <p className={`m-0 flex min-w-0 items-baseline gap-2 ${className}`}>
      <span className="min-w-0 truncate">{line}</span>
      {/* The reasons on the link, on hover and keyboard focus alike: what there is to fix. */}
      <Tip text={out.reasons.join("\n")} className="whitespace-pre-line">
        <Link
          to="/projects/$project/repos"
          params={{ project: project.id }}
          onClick={onFix}
          className="shrink-0 rounded-sm font-medium !text-attnTx !underline"
        >
          Fix in Repos
        </Link>
      </Tip>
    </p>
  );
}
