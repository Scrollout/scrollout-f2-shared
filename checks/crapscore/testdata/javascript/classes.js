export class Counter {
  count = 0;

  constructor(step = 1) {
    this.step = step;
  }

  get value() {
    return this.count;
  }

  // The second module with this name: Counter.value#2.
  set value(next) {
    if (next < 0) throw new RangeError("negative");
    this.count = next;
  }

  add() {
    this.count += this.step;
    return this;
  }

  static from(list) {
    const counter = new Counter();
    for (const n of list) counter.value += n;
    return counter;
  }

  *countdown() {
    while (this.count > 0) {
      yield this.count;
      this.count -= 1;
    }
  }

  async later(gate) {
    await gate;
    return this.count;
  }
}

export class LoudCounter extends Counter {
  constructor(name) {
    super(2);
    this.name = name;
  }

  add() {
    super.add();
    return `${this.name}: ${this.value}`;
  }
}
