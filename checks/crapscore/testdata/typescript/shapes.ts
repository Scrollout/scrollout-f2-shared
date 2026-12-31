import type { Sized } from "./types.ts";

// An abstract method has no body, so it is no module.
export abstract class Shape {
  readonly label?: string;
  protected scale?: number = 1;

  abstract area(factor?: number): number;

  describe(): string {
    return `area ${this.area()}`;
  }
}

export class Square extends Shape implements Sized {
  declare unit?: "cm" | "mm";
  size: number;

  constructor(size: number) {
    super();
    this.size = size;
  }

  // Two signatures and one body: one module.
  side(): number;
  side(next: number): number;
  side(next?: number): number {
    if (next === undefined) return this.size;
    this.size = next;
    return next;
  }

  area(factor: number = 1): number {
    return this.size * this.size * factor;
  }
}
