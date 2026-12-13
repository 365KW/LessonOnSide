export type SeatPosition = { row: number; col: number };
export type SeatLayout = { columns: number; rows: number; positions: Map<number, SeatPosition> };

export function seatPositions(total: number, columns: number, rows?: number): Map<number, SeatPosition> {
  const cols = Math.max(1, Math.min(columns || 10, Math.max(1, total)));
  const rowCount = seatRows(total, cols, rows);
  const positions = new Map<number, SeatPosition>();
  let next = 1;
  const put = (row: number, col: number) => {
    if (next <= total && row >= 0 && row < rowCount && col >= 0 && col < cols) {
      positions.set(next++, { row, col });
    }
  };

  if (rowCount === 1) {
    for (let col = 0; col < cols; col++) put(0, col);
    return positions;
  }

  for (let row = rowCount - 1; row >= 0; row--) put(row, cols - 1);

  let right = cols - 2;
  while (right >= 1) {
    const left = right - 1;
    if (left < 1) {
      for (let row = rowCount - 1; row >= 0; row--) put(row, right);
      break;
    }
    for (let row = rowCount - 1; row >= 0; row--) put(row, right);
    for (let row = 0; row < rowCount; row++) put(row, left);
    right -= 2;
  }

  if (cols > 1) {
    for (let row = rowCount - 1; row >= 0; row--) put(row, 0);
  }
  return positions;
}

export function seatRows(total: number, columns: number, rows?: number): number {
  const cols = Math.max(1, Math.min(columns || 10, Math.max(1, total)));
  const needed = Math.max(1, Math.ceil(total / cols));
  return Math.max(needed, Math.floor(rows || 0));
}

export function seatLayout(total: number, columns: number, rows?: number): SeatLayout {
  const cols = Math.max(1, Math.min(columns || 10, Math.max(1, total)));
  return { columns: cols, rows: seatRows(total, cols, rows), positions: seatPositions(total, cols, rows) };
}
