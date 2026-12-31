export function closes(log: string[]): unknown {
  try {
    return log.length;
  } finally {
    if (log.length > 0) log.pop();
  }
}
