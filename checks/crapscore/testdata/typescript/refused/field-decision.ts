const limits: { size?: number } = { size: 10 };

export class Box {
  name = "box";
  size: number = limits.size ?? 5;
}
