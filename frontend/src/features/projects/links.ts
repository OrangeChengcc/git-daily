export function projectDetailHref(fullName: string): string {
  return `/projects/${fullName.split("/").map(encodeURIComponent).join("/")}`;
}
