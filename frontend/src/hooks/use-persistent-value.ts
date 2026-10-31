"use client";

import { useCallback, useSyncExternalStore } from "react";

const memory = new Map<string, string>();
const changeEvent = "gitdaily-storage";
const serverSnapshot = () => null;

function read(key: string, fallback: string): string {
  if (memory.has(key)) return memory.get(key)!;
  try {
    return window.localStorage.getItem(key) ?? fallback;
  } catch {
    return fallback;
  }
}

export function usePersistentValue(key: string, fallback: string) {
  const subscribe = useCallback((onChange: () => void) => {
    const onStorage = (event: StorageEvent) => {
      if (event.key === key || event.key === null) {
        memory.delete(key);
        onChange();
      }
    };
    const onLocalChange = (event: Event) => {
      if ((event as CustomEvent<string>).detail === key) onChange();
    };
    window.addEventListener("storage", onStorage);
    window.addEventListener(changeEvent, onLocalChange);
    return () => {
      window.removeEventListener("storage", onStorage);
      window.removeEventListener(changeEvent, onLocalChange);
    };
  }, [key]);

  const getSnapshot = useCallback(() => read(key, fallback), [key, fallback]);
  const snapshot = useSyncExternalStore(subscribe, getSnapshot, serverSnapshot);

  const write = useCallback((value: string): boolean => {
    memory.set(key, value);
    let persisted = true;
    try {
      window.localStorage.setItem(key, value);
    } catch {
      persisted = false;
    }
    window.dispatchEvent(new CustomEvent(changeEvent, { detail: key }));
    return persisted;
  }, [key]);

  return [snapshot, write] as const;
}
