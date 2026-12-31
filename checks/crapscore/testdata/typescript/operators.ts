export interface Settings {
  port?: number;
}

export type Item = { name?: string; count?: number; open?: boolean | string };

// "?" after the name of a property is a type, not a decision.
export type User = { address?: { city?: string; street?: string } };

export type Hooks = { prefix?: string; send?: (text: string) => string };

export function port(settings: Settings): number {
  return settings.port ?? 25;
}

// Three assignments with a decision: complexity 4. Tested paths 2 of 4.
export function fill(item: Item): string {
  item.name ??= "none";
  item.count ||= 1;
  item.open &&= "yes";
  return `${item.name} ${item.count} ${item.open}`;
}

// Each "?." is a decision: complexity 3. If the first one ends the chain, the second one does not count.
export function city(user: User | undefined): string | undefined {
  return user?.address?.city;
}

// One "?." for the complete rest of the chain: complexity 2.
export function street(user: User | null): string | undefined {
  return user?.address!.street;
}

export function firstOf(list?: number[]): number | undefined {
  return list?.[0];
}

// An optional call with a simple target. The function gets the correct "this".
export function notify(hooks: Hooks, text: string): string | undefined {
  return hooks.send?.(text);
}

// Three decisions: complexity 4.
export function notifyFirst(hooks: { list: ((text: number) => number)[] } | undefined, text: number): number | string {
  return hooks?.list[0]?.(text) ?? "nobody";
}
