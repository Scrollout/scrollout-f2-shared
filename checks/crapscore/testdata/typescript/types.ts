// Only types: this file has no module.
export type NameOf<T> = T extends string ? "text" : T extends number ? "number" : "other";

export type SizeOf<T> = T extends { size?: infer S } ? S : never;

export type Optional<T> = { readonly [K in keyof T]?: T[K] };

export type Reader<T = string> = (value?: T, next?: () => void) => T | undefined;

export type Range = [from: number, to?: number];

export interface Sized {
  size?: number;
  readonly unit?: "cm" | "mm";
  area(factor?: number): number;
  onChange?(size: number): void;
  new?: (size: number) => Sized;
}

export declare function measured(value: Sized, exact?: boolean): boolean;
