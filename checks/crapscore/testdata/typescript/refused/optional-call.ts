export function run(hooks: Map<string, (text: string) => void>): void {
  return hooks.get("start")?.("now");
}
