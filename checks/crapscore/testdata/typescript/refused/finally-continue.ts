export function closes(log: { close(): void }[]): void {
  for (const entry of log) {
    try {
      entry.close();
    } finally {
      continue;
    }
  }
}
