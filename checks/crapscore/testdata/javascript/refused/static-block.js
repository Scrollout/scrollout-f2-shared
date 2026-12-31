export class Registry {
  static entries = new Map();

  static {
    Registry.entries.set("first", 1);
  }
}
