"use client";

import { useCallback, useEffect, useRef } from "react";
import { Icon } from "@/components/ui/icon";

interface SavedProjectSearchProps {
  query: string;
  onQueryChange: (query: string) => void;
}

export function SavedProjectSearch({ query, onQueryChange }: SavedProjectSearchProps) {
  const inputRef = useRef<HTMLInputElement>(null);

  const focusSearch = useCallback(() => {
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
        focusSearch();
      }
      if (event.key === "Escape" && document.activeElement === inputRef.current) {
        onQueryChange("");
        inputRef.current?.blur();
      }
    }
    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, [focusSearch, onQueryChange]);

  return (
    <div
      id="search-box"
      className={`search${query ? " has-query" : ""}`}
      role="search"
    >
      <button type="button" id="search-toggle" className="search-toggle" aria-label="聚焦搜索" onClick={focusSearch}>
        <Icon name="search" />
      </button>
      <input
        ref={inputRef}
        id="search"
        type="search"
        placeholder="搜索项目"
        aria-label="搜索项目"
        autoComplete="off"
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
