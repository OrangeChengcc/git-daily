"use client";

import { useEffect, useRef, type MouseEvent } from "react";
import { flushSync } from "react-dom";
import { Icon } from "@/components/ui/icon";
import { usePersistentValue } from "@/hooks/use-persistent-value";

function applyTheme(theme: "light" | "dark") {
  document.documentElement.dataset.theme = theme;
  document.querySelector('meta[name="theme-color"]')?.setAttribute("content", theme === "dark" ? "#000000" : "#fbfbfd");
}

export function ThemeToggle() {
  const [theme, writeTheme] = usePersistentValue("gitdaily-theme", "light");
  const transitioning = useRef(false);
  const dark = theme === "dark";

  useEffect(() => {
    if (theme !== null) applyTheme(dark ? "dark" : "light");
  }, [dark, theme]);

  async function toggleTheme(event: MouseEvent<HTMLButtonElement>) {
    const root = document.documentElement;
    if (transitioning.current || root.hasAttribute("data-theme-transition")) return;

    const nextTheme = root.dataset.theme === "dark" ? "light" : "dark";
    const commit = () => flushSync(() => {
      applyTheme(nextTheme);
      writeTheme(nextTheme);
    });

    if (!document.startViewTransition || matchMedia("(prefers-reduced-motion: reduce)").matches) {
      commit();
      return;
    }

    // Use the button center for mouse, touch, and keyboard activation alike.
    const bounds = event.currentTarget.getBoundingClientRect();
    const x = bounds.left + bounds.width / 2;
    const y = bounds.top + bounds.height / 2;
    const radius = Math.hypot(Math.max(x, innerWidth - x), Math.max(y, innerHeight - y));

    transitioning.current = true;
    root.style.setProperty("--theme-reveal-x", `${x}px`);
    root.style.setProperty("--theme-reveal-y", `${y}px`);
    root.style.setProperty("--theme-reveal-radius", `${Math.ceil(radius)}px`);
    root.dataset.themeTransition = nextTheme;
    try {
      const transition = document.startViewTransition(commit);
      // CSS clips the dark snapshot from its first frame, including in Ego Lite.
      // A skipped transition still commits the theme and resolves `finished`.
      void transition.ready.catch(() => {});
      await transition.finished;
    } catch {
      commit();
    } finally {
      delete root.dataset.themeTransition;
      root.style.removeProperty("--theme-reveal-x");
      root.style.removeProperty("--theme-reveal-y");
      root.style.removeProperty("--theme-reveal-radius");
      transitioning.current = false;
    }
  }

  return <button
    type="button"
    className="theme-toggle"
    id="theme-toggle"
    aria-label={dark ? "切换到浅色模式" : "切换到深色模式"}
    aria-pressed={dark}
    onClick={toggleTheme}
  ><Icon name={dark ? "sun" : "moon"} /></button>;
}
