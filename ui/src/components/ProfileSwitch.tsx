import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ApiError } from "../api/client";
import type { SwitchText } from "../app/agentProfiles";
import { keys } from "../app/queries";
import { Confirm } from "./Overlays";
import { useToast } from "./Toasts";

// Switching an agent's or a project's profile (wiki/product/features/project-team.md): the
// server stops the agents it affects, so while one of them is up the CEO confirms first;
// otherwise it goes at once. Either way a toast says what happens next.

/** switchTo(text, save) runs the switch, through text's dialog when it has one; dialog is that
 * dialog, to render. The select shows the server's value: a refusal leaves it as it was, a
 * profile saved but an agent not stopped (NOT_STOPPED) shows the new one, with the server's
 * message. */
export function useProfileSwitch() {
  const queries = useQueryClient();
  const toast = useToast();
  const [asking, setAsking] = useState<{ text: SwitchText; save: () => Promise<unknown> }>();
  const run = async (text: SwitchText, save: () => Promise<unknown>) => {
    try {
      await save();
      if (text.toast) toast({ title: "Profile saved", body: text.toast, color: "var(--ok)" });
    } finally {
      // A refusal may still have saved it (NOT_STOPPED), and the stops change the instances.
      await Promise.all([
        queries.invalidateQueries({ queryKey: keys.projects }),
        queries.invalidateQueries({ queryKey: keys.instances }),
      ]);
    }
  };
  const switchTo = (text: SwitchText, save: () => Promise<unknown>) => {
    if (text.confirm) return setAsking({ text, save });
    run(text, save).catch((e: Error) =>
      toast({ title: notSwitched(e), body: e.message, color: "var(--err)" }),
    );
  };
  const dialog = asking?.text.confirm && (
    <Confirm
      open
      title={asking.text.confirm.title}
      body={asking.text.confirm.body}
      action="Switch"
      onConfirm={() => run(asking.text, asking.save)}
      onClose={() => setAsking(undefined)}
    />
  );
  return { switchTo, dialog };
}

function notSwitched(e: Error): string {
  return e instanceof ApiError && e.code === "NOT_STOPPED" ? "Saved, not stopped" : "Not switched";
}
