const limits = { size: 10 };

export class Box {
  name = "box";
  size = limits.size ?? 5;
}
