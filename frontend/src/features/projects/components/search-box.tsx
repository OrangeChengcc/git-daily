"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { Icon } from "@/components/ui/icon";

interface SearchBoxProps {
  query: string;
  onQueryChange: (query: string) => void;
}

export function SearchBox({ query, onQueryChange }: SearchBoxProps) {
  const inputRef = useRef<HTMLInputElement>(null);
  const [hovered, setHovered] = useState(false);
  const [focused, setFocused] = useState(false);
  const [opened, setOpened] = useState(false);
  const expanded = hovered || focused || opened || query.length > 0;

  const openSearch = useCallback(() => {
    setOpened(true);
    requestAnimationFrame(() => inputRef.current?.focus());
  }, []);

  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      if (event.isComposing) return;
      const target = event.target;
      const editing = target instanceof HTMLElement &&
        (target.matches("input, textarea, select") || target.isContentEditable);
      if (((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") ||
          (event.key === "/" && !editing && !event.metaKey && !event.ctrlKey && !event.altKey)) {
        event.preventDefault();
        openSearch();
      }
      if (event.key === "Escape" && document.activeElement === inputRef.current) {
        onQueryChange("");
        setOpened(false);
        inputRef.current?.blur();
      }
    }
    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, [openSearch, onQueryChange]);

  return (
    <div
      id="search-box"
      className={`search${expanded ? " is-open" : ""}${query ? " has-query" : ""}`}
      role="search"
      onPointerEnter={(event) => { if (event.pointerType === "mouse") setHovered(true); }}
      onPointerLeave={() => setHovered(false)}
      onFocusCapture={() => setFocused(true)}
      onBlurCapture={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget as Node | null)) {
          setFocused(false);
          setOpened(false);
        }
      }}
    >
      <button type="button" id="search-toggle" className="search-toggle" aria-label="展开搜索" aria-expanded={expanded} aria-controls="search" onClick={openSearch}>
        <Icon name="search" />
      </button>
      <input
        ref={inputRef}
        id="search"
        type="search"
        placeholder="搜索项目"
        aria-label="搜索项目"
        autoComplete="off"
        tabIndex={expanded ? 0 : -1}
        value={query}
        onChange={(event) => onQueryChange(event.target.value)}
      />
      <button
        type="button"
        id="clear-search"
        className="search-clear"
        aria-label="清空搜索"
        hidden={!query}
        onClick={() => { onQueryChange(""); inputRef.current?.focus(); }}
      >
        <Icon name="close" />
      </button>
    </div>
  );
}
