export class Counter {
  count: number = 0;
  readonly step: number;

  constructor(step: number = 1) {
    this.step = step;
  }

  get value(): number {
    return this.count;
  }

  // The second module with this name: Counter.value#2.
  set value(next: number) {
    if (next < 0) throw new RangeError("negative");
    this.count = next;
  }

  add(): this {
    this.count += this.step;
    return this;
  }

  static from(list: number[]): Counter {
    const counter = new Counter();
    for (const n of list) counter.value += n;
    return counter;
  }

  *countdown(): Generator<number> {
    while (this.count > 0) {
      yield this.count;
      this.count -= 1;
    }
  }

  async later(gate: Promise<void> | null): Promise<number> {
    await gate;
    return this.count;
  }
}

export class LoudCounter extends Counter {
  name: string;

  constructor(name: string) {
    super(2);
    this.name = name;
  }

  override add(): this {
    super.add();
    this.name += "!";
    return this;
  }
}
