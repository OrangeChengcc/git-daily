export interface ProjectPresentation {
  displayName: string;
  letter: string;
  background: string;
  foreground: string;
}

const palette = [
  { background: "#f2f2f7", foreground: "#48484a" },
  { background: "#f0edfb", foreground: "#6b50a0" },
  { background: "#eaf4ed", foreground: "#39734b" },
  { background: "#edf2f7", foreground: "#466b91" },
  { background: "#f9f3e5", foreground: "#806526" },
  { background: "#faedef", foreground: "#a14b63" },
  { background: "#e8f4f3", foreground: "#30756f" },
  { background: "#faf0e8", foreground: "#975c31" },
] as const;

export function projectPresentation(id: string, githubName?: string, fullName?: string): ProjectPresentation {
  // Keep colors stable across renders and independent of the project list order.
  let hash = 2166136261;
  for (const character of id) {
    hash = Math.imul(hash ^ character.codePointAt(0)!, 16777619) >>> 0;
  }
  const displayName = githubName?.trim() || (fullName || id).split("/").pop() || id;
  return {
    displayName,
    ...palette[hash % palette.length],
    letter: Array.from(displayName).slice(0, 2).join(""),
  };
}
