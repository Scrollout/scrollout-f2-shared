export function run(hooks) {
  return hooks.find("start")?.("now");
}
