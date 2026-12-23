import assert from "node:assert/strict";
import { test } from "node:test";
import { toText, toTree, type NodeLike, type Tree } from "../packages/ui/src/richdom.ts";

const node = (x: Tree | string): NodeLike => typeof x === "string" ? { nodeType: 3, nodeName: "#text", nodeValue: x, childNodes: [] }
  : { nodeType: 1, nodeName: x.tag.toUpperCase(), nodeValue: null, childNodes: x.kids.map(node), getAttribute: (k) => x.attrs?.[k] ?? null };
const box = (kids: (Tree | string)[]) => node({ tag: "div", kids });
const e = (tag: string, ...kids: (Tree | string)[]): Tree => ({ tag, kids });

const LETTER = `## {{org.name}}

ที่ {{letter.no}}

วันที่ {{letter.date}}

เรื่อง **ผลการพิจารณา {{title}}** ตามที่ *ท่าน* ยื่นไว้
บรรทัดต่อไป

- ข้อหนึ่ง
- ข้อสอง
  ต่อ

3. สาม
4. สี่

> อ้างถึง
> ระเบียบ

---

| รายการ | จำนวน |
| --- | --- |
| ก | 1 |

ดู [ระเบียบ](https://example.go.th/a_(1)) หรือ https://example.go.th`;

test("a text comes back from the box as it went in", () => {
  assert.equal(toText(box(toTree(LETTER, true))), LETTER);
  assert.equal(toText(box(toTree("", true))), "");
  assert.equal(toText(box(toTree("# A\nb", true))), "# A\n\nb");
});
test("places are chips only where data can be put in", () => {
  assert.deepEqual(toTree("ที่ {{a.b}}", true), [{ tag: "p", kids: ["ที่ ", { tag: "span", kids: [], attrs: { "data-slot": "a.b" } }] }]);
  assert.deepEqual(toTree("ที่ {{a.b}}", false), [{ tag: "p", kids: ["ที่ ", "{{a.b}}"] }]);
});
test("what browsers make while somebody writes", () => {
  assert.equal(toText(box(["ลอย", e("div", "ใน ", e("strong", e("b", "หนา "), "มาก")), e("p", e("br")), e("p", e("ul", e("li", "ก"), e("li", e("br"))))])), "ลอย\n\nใน **หนา มาก**\n\n- ก");
  assert.equal(toText(box([e("h3", "หัว", e("br")), e("p", "ก\u200b", e("br"), "ข\u00a0ค")])), "## หัว\n\nก\nข ค");
  assert.equal(toText(box([e("p", e("b", "หนึ่ง", e("br"), "สอง"))])), "**หนึ่ง**\n**สอง**"); // a mark never reaches over a line
  assert.equal(toText(box([e("ul", e("li", "ก", e("ul", e("li", "ข"))), e("li", e("p", "ค")))])), "- ก\n- ข\n- ค");
  assert.equal(toText(box([e("p", e("b", ""), e("i", " "))])), "");
});
