export function closes(log) {
  try {
    log.push("open");
  } finally {
    return "closed";
  }
}
