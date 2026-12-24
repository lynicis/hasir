import { vi } from "bun:test";

/**
 * Spies on an object method (including module namespace exports) and restores
 * its previous mock implementation when done. In Bun, `spyOn()` on an existing
 * `mock()` returns the same instance, and `mockRestore()` clears its
 * implementation instead of restoring it.
 */
export function spyMethod<T extends object, K extends keyof T>(
  target: T,
  key: K
) {
  const current = target[key] as {
    getMockImplementation?: () => ((...args: unknown[]) => unknown) | undefined;
  };
  const previous = current?.getMockImplementation?.();
  const spy = vi.spyOn(target, key as never);
  spy.mockClear();
  return {
    spy,
    restore() {
      spy.mockClear();
      if (previous) spy.mockImplementation(previous as never);
      else spy.mockRestore();
    },
  };
}
