export function reads(open) {
  using file = open();
  return file.text;
}
