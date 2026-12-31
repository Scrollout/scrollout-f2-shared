export function closes(log: string[]): unknown {
  try {
    log.push("open");
  } finally {
    throw new Error("closed");
  }
}
