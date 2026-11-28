import { useParams } from "@tanstack/react-router";
import type { Project } from "../../api/client";
import { useProjects } from "../../app/queries";

/** The project shown, for its sections: the page renders them only once it
 * is known. */
export function useProject(): Project {
  const { project: id } = useParams({ from: "/projects/$project" });
  const project = useProjects().data?.find((p) => p.id === id);
  if (!project) throw new Error(`no project ${id}`);
  return project;
}
