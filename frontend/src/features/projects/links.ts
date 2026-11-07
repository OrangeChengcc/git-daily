export function projectReturnPath(value: unknown): string {
  if (typeof value !== "string" || !value.startsWith("/") || /[\\\x00-\x20]/.test(value)) return "/daily";
  try {
    const url = new URL(value, "https://gitdaily.invalid");
    if (url.origin !== "https://gitdaily.invalid" || !["/search", "/daily", "/trending", "/saved"].includes(url.pathname)) return "/daily";
    return url.pathname + url.search + url.hash;
  } catch { return "/daily"; }
}

export function projectDetailHref(fullName: string, returnTo?: string): string {
  const path = `/projects/${fullName.split("/").map(encodeURIComponent).join("/")}`;
  return returnTo ? `${path}?return_to=${encodeURIComponent(projectReturnPath(returnTo))}` : path;
}

export function safeHttps(value?: string | null, hostname?: string) {
  try {
    const url = new URL(value || "");
    return url.protocol === "https:" && (!hostname || url.hostname === hostname) ? url.href : undefined;
  } catch { return undefined; }
}
