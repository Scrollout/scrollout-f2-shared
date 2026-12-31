export function closes(log: string[]): unknown {
  try {
    log.push("open");
  } finally {
    return "closed";
  }
}
