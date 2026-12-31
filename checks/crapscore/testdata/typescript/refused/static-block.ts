export class Registry {
  static entries = new Map<string, number>();

  static {
    Registry.entries.set("first", 1);
  }
}
