export function port(settings) {
  return settings.port ?? 25;
}

// Three assignments with a decision: complexity 4. Tested paths 2 of 4.
export function fill(item) {
  item.name ??= "none";
  item.count ||= 1;
  item.open &&= "yes";
  return `${item.name} ${item.count} ${item.open}`;
}

// Each "?." is a decision: complexity 3. If the first one ends the chain, the second one does not count.
export function city(user) {
  return user?.address?.city;
}

// One "?." for the complete rest of the chain: complexity 2.
export function street(user) {
  return user?.address.street;
}

export function firstOf(list) {
  return list?.[0];
}

// An optional call with a simple target. The function gets the correct "this".
export function notify(hooks, text) {
  return hooks.send?.(text);
}

// Three decisions: complexity 4.
export function notifyFirst(hooks, text) {
  return hooks?.list[0]?.(text) ?? "nobody";
}
