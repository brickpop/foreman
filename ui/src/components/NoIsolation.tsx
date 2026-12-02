import { Link } from "@tanstack/react-router";
import { useMaintenance } from "../app/queries";

/** The Dashboard's red notice while agents run directly on this machine (wiki/product/features/
 * dashboard.md#no-isolation): only Settings → Agents says so otherwise, where the CEO may never
 * look. Nothing while they run in containers, or until the server answers. */
export function NoIsolation() {
  const running = useMaintenance().data?.running;
  if (running !== "direct") return null;
  return (
    <p className="m-0 rounded-lg border border-err px-3 py-2 text-[13px] text-err">
      Agents run with no isolation: they can read Foreman's logins and secrets, and change any
      branch or file your user can.{" "}
      <Link
        to="/settings/$tab"
        params={{ tab: "agents" }}
        className="font-medium !text-err underline underline-offset-2"
      >
        Settings → Agents
      </Link>
    </p>
  );
}
