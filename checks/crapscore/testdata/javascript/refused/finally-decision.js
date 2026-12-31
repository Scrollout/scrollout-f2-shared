export function closes(log) {
  try {
    return log.length;
  } finally {
    if (log.length > 0) log.pop();
  }
}
