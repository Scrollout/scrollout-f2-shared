export function closes(log) {
  try {
    log.push("open");
  } finally {
    throw new Error("closed");
  }
}
