export function reads(open: () => Disposable & { text: string }): string {
  using file = open();
  return file.text;
}
