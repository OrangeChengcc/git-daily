export function projectDetailHref(fullName: string): string {
  return `/projects/${fullName.split("/").map(encodeURIComponent).join("/")}`;
}

export function safeHttps(value?: string | null, hostname?: string) {
  try {
    const url = new URL(value || "");
    return url.protocol === "https:" && (!hostname || url.hostname === hostname) ? url.href : undefined;
  } catch { return undefined; }
}
