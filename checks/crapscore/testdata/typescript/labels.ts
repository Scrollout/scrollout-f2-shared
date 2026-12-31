// A label adds 0. Two loops and two "if": complexity 5.
// Each row is (1, outer next, outer end, inner next, inner end, zero true, zero false, equal true, equal false).
// []           gives (1, 0, 1, 0, 0, 0, 0, 0, 0)
// [[]]         gives (1, 1, 1, 0, 1, 0, 0, 0, 0)
// [[0, 5]]     gives (1, 1, 1, 1, 0, 1, 0, 0, 0)
// [[1], [5]]   gives (1, 2, 0, 2, 1, 0, 2, 1, 1)
// Tested paths 4.
export function findRow(rows: number[][], wanted: number): number {
  let found = -1;
  search: for (const [index, row] of rows.entries()) {
    for (const cell of row) {
      if (cell === 0) continue search;
      if (cell === wanted) {
        found = index;
        break search;
      }
    }
  }
  return found;
}

// A label for a block: only the "if" counts.
export function shorten(text: string): string {
  let result = text;
  cut: {
    if (text.length < 3) break cut;
    result = text.slice(0, 3);
  }
  return result;
}
