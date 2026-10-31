import type { components } from "@/lib/api/generated";
import type { ProjectPresentation } from "./presentation";

export type Category = string;
export type View = "discover" | "saved";
export type Project = components["schemas"]["Project"] & ProjectPresentation;
export type ProjectsResponse = components["schemas"]["ProjectsResponse"];
