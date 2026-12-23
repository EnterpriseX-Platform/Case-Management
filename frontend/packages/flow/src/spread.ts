// The cards of a read-only drawing are wider than the boxes BPMN draws, so what
// stands to the right of a card has to move along, or the card covers it.
export type Box = { x: number; y: number; w: number; h: number };

/** How far each box moves right. Boxes in one column move together, so what stood under each other still does. */
export function shifts(boxes: Box[], gap: number): number[] {
  const mid = (b: Box) => b.x + b.w / 2, order = boxes.map((_, i) => i).sort((a, b) => mid(boxes[a]) - mid(boxes[b]));
  const out = boxes.map(() => 0), placed: number[] = [];
  let by = 0;
  for (let i = 0; i < order.length;) {
    const column = [order[i++]];
    while (i < order.length && mid(boxes[order[i]]) - mid(boxes[column[0]]) < 12) column.push(order[i++]);
    for (const c of column) for (const p of placed) {
      const a = boxes[p], b = boxes[c];
      if (a.y < b.y + b.h && b.y < a.y + a.h) by = Math.max(by, a.x + out[p] + a.w + gap - b.x);
    }
    for (const c of column) out[c] = by;
    placed.push(...column);
  }
  return out;
}
