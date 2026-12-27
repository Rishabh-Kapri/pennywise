/** An error's own message, or `fallback` when it has none. */
export function errorMessage(err: unknown, fallback: string): string {
  if (err && typeof err === 'object' && 'message' in err && typeof err.message === 'string' && err.message) {
    return err.message;
  }
  return fallback;
}

/**
 * The message of a thrown Error, or `fallback`. Unlike errorMessage, a plain
 * object with a message (a thunk's serialized error) gets the fallback.
 */
export function errorText(err: unknown, fallback = 'Please try again.'): string {
  return err instanceof Error && err.message ? err.message : fallback;
}
