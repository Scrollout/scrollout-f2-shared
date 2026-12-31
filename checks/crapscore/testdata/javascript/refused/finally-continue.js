export function closes(log) {
  for (const entry of log) {
    try {
      entry.close();
    } finally {
      continue;
    }
  }
}
