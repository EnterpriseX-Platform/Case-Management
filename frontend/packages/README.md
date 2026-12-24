# ชุดย่อยของ low-code

โฟลเดอร์นี้คือส่วน low-code ที่ถอดไปใช้ในระบบอื่นได้ แต่ละชุดไม่รู้จักระบบ Case Management เลย ถ้าต้องใช้ข้อมูลอะไรจะถามจากระบบที่นำไปใช้

| ชุด | ทำอะไร | ต้องใช้ร่วมกับ |
|---|---|---|
| `@lowcode/core` | ข้อความ เงื่อนไข สูตร ตัวเลือก และจุดเชื่อมกับระบบที่นำไปใช้ | – |
| `@lowcode/ui` | ช่องกรอก กล่องโต้ตอบ ตัวเลือก และชิ้นส่วนเล็ก ๆ | core |
| `@lowcode/forms` | สร้างแบบฟอร์ม กรอก ตาราง คะแนน ไฟล์ และพิมพ์ | core, ui |
| `@lowcode/dashboards` | แดชบอร์ด กราฟ ตาราง ตัวกรอง และตัวสร้าง | core, ui |
| `@lowcode/tables` | ตารางรายการที่เลือกคอลัมน์ได้ | core, ui |
| `@lowcode/flow` | แสดงและวาดขั้นตอนงาน (BPMN) | core, ui |
| `@lowcode/data` | รายการ ฟอร์ม และปุ่มสำหรับข้อมูลของระบบอื่น | core, ui, forms |
| `@lowcode/look` | ปรับหน้าตา สี ตัวอักษร พร้อมดูตัวอย่างสด | core, ui |

## สร้างแพ็กเกจ

```bash
npm run parts
```

ได้แพ็กเกจพร้อมติดตั้งใน `packages/dist/<ชุด>` (JavaScript, ชนิดข้อมูล, `style.css` และคำไทย) ถ้าต้องการบางชุดให้ใส่ชื่อ เช่น `npm run parts -- forms` ชุดที่ต้องใช้ร่วมกันจะถูกสร้างให้ด้วย

สไตล์และคำไทยถูกดึงจากของระบบหลักตามที่ชุดนั้นใช้จริง จึงแก้ที่เดียว ห้ามแก้ไฟล์ใน `dist`

## นำไปใช้

```tsx
import "@lowcode/forms/style.css";
import { configure } from "@lowcode/core/host";
import { addWords, setLanguage } from "@lowcode/core/i18n";
import words from "@lowcode/forms/th";
import FormRenderer, { validate } from "@lowcode/forms/FormRenderer";

addWords(words); setLanguage("th");
configure({ people: () => fetch("/my/users").then((r) => r.json()) });
```

- `configure` ใส่เท่าที่มี ส่วนที่ไม่มีคำตอบจะไม่แสดง รายการทั้งหมดอยู่ใน `core/src/host.ts` และ `sources.ts` ของแต่ละชุด
- หน้าตา: ใส่ `@lowcode/look/style.css` ต่อท้าย แล้วเรียก `applyTheme(effective({}, { accent: "#005d5d", font: "Prompt", radius: 8, design: { ground: "#f4f4f4" } }))` จาก `@lowcode/look/theme` ครั้งเดียว ทุกชุดจะเปลี่ยนตาม
- ชุดเหล่านี้ไม่มีไฟล์ฟอนต์มาด้วย ระบบที่นำไปใช้ต้องใส่ฟอนต์เอง ดู `examples/loan-desk/app/fonts.css`
- หน้าที่ไม่มีสไตล์ของตัวเอง ให้ใส่ `@lowcode/core/page.css` ก่อนไฟล์อื่น
- ครอบส่วนที่ใช้ชุดเหล่านี้ด้วย `class="main"` และตั้ง `--hdr` เป็นความสูงของแถบหัวเว็บ
- แท็บ “โค้ด” ในตัวสร้างแบบฟอร์มให้โค้ดที่ใช้ชุดเหล่านี้ได้ทันที
- ตัวอย่างระบบที่ไม่ใช่ Case อยู่ที่ `examples/loan-desk`

## กติกาเมื่อแก้โค้ดในนี้

- ห้าม import `@/…` หรือเรียก `/api/…` ให้ถามผ่าน `configure` แทน แล้วต่อเข้ากับระบบนี้ที่ `src/components/Parts.tsx`
- ชุดหนึ่งใช้ได้เฉพาะชุดที่ระบุใน `parts.mjs`
- `test/borders.test.ts` ตรวจสองข้อนี้ให้ทุกครั้ง
