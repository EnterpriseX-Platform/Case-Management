// Whole pages to begin with, made for a kind of work: its own composition,
// colours, drawing and words. The words are Thai, because they become the
// words of the page and are then changed on it. No page promises what only the
// agency can know (days, telephone numbers): such places say what to write.
//
//   siteTemplates                       what there is to choose from
//   makePages("grants", app, { for: "site", services, old })
//                                       the screens, ready to save, and the look
import type { FileRef, PageButton, PageRow, Screen, Section, Widget } from "./api";
import type { Theme } from "@lowcode/look/theme";
import { part, type Text } from "@lowcode/core/text";

export type PageUse = "site" | "home";
export type SiteTemplate = { key: string; /** English; t() gives the Thai */ name: string; about: string; /** differences from the look of the organisation, for site.theme or the theme of the app */ theme: Theme };
export type PageApp = { key: string; name: Text; intro?: Text };
type Known = { process: string; title: Text }[];
export type PageMade = { /** the first page */ home: Screen; /** further pages of a site */ pages: Screen[]; theme: Theme };

const look = (accent: string, spark: string, font: string, d: { ground?: string; ink: string; title: string; heading?: string; radius: number; third: string }): Theme => ({
  accent, header: "#ffffff", font, radius: d.radius, design: { ground: d.ground ?? "#ffffff", surface: "#ffffff", ink: d.ink, title: d.title, heading: d.heading, cardRadius: d.radius, icons: "on", mark: "tint", button: "corner", field: "box", card: "line", table: "lines", headingSize: 26, charts: [accent, spark, d.third, "#8a4f7d", "#66727f"] },
});
export const siteTemplates: SiteTemplate[] = [
  { key: "agency", name: "Services of an agency", about: "A search in the middle, all services, news and contact", theme: look("#1d4f91", "#d99a2b", "Anuphan", { ink: "#16243a", title: "#14315c", radius: 6, third: "#2f8f83" }) },
  { key: "grants", name: "Grants and funds", about: "What is open now, who may apply and what happens after", theme: look("#1e6b45", "#e0a526", "Noto Sans Thai", { ink: "#17291f", title: "#124a2f", heading: "Bai Jamjuree", radius: 10, third: "#3a78a8" }) },
  { key: "permits", name: "Permits and licences", about: "Papers to have ready, the list of permits, following a request", theme: look("#0f5e75", "#cf6a1c", "IBM Plex Sans Thai", { ink: "#152a31", title: "#0b4354", radius: 2, third: "#5b7f2b" }) },
  { key: "complaints", name: "Complaints and requests for help", about: "Telling about a problem at once, and what is done about it", theme: look("#86245f", "#efb71b", "Prompt", { ink: "#2b1a26", title: "#5f1743", radius: 12, third: "#2c7a86" }) },
  { key: "budget", name: "Budget and planning", about: "The rounds of the year, forms and guides, figures", theme: look("#4b3a8f", "#dd9a14", "Sarabun", { ink: "#211d35", title: "#33276a", radius: 4, third: "#2f8f83" }) },
  { key: "internal", name: "Services for our own staff", about: "Everything people at work ask for, on one page", theme: look("#a8430d", "#2f74b5", "Kanit", { ink: "#2e2019", title: "#6f2c08", heading: "Kanit", radius: 14, third: "#3d8361" }) },
];

// ---- writing pages down
const b = (widget: string, p: Partial<Widget> = {}, width = 12): Widget => ({ widget, width, ...p });
const row = (ground: Section["ground"], cols: Widget | Widget[], s: Omit<Section, "ground"> = {}): PageRow => ({ ground, ...s, cols: Array.isArray(cols) ? cols : [cols] });
const list = (...x: string[][]) => x.map(([title, text]) => ({ title, ...(text ? { text } : {}) }));
const go = (to: PageButton["to"], title: string, ref?: string): PageButton => ({ to, title, ...(ref ? { ref } : {}) });

const CODE = { title: "ติดตามเรื่องที่ยื่นไว้", text: "กรอกรหัสที่ได้รับตอนยื่น เพื่อดูว่าเรื่องอยู่ขั้นตอนไหน" };
const FOLLOW = ["จะรู้ได้อย่างไรว่าเรื่องไปถึงไหนแล้ว", "ใช้รหัสที่ได้รับตอนยื่นคำขอเปิดดูได้ทุกเวลา หากเจ้าหน้าที่ขอข้อมูลเพิ่ม จะเห็นในหน้าเดียวกันและตอบกลับได้ทันที"];
const DRAFT = ["กรอกแบบฟอร์มไม่เสร็จในครั้งเดียวได้หรือไม่", "ได้ กลับมาที่เครื่องและหน้าต่างเดิมแล้วกรอกต่อจากที่ค้างไว้ได้ ตราบใดที่ยังไม่ได้กดส่ง"];
const LOST = ["ทำรหัสติดตามหาย ทำอย่างไร", "ติดต่อหน่วยงานตามช่องทางด้านล่าง และเตรียมเลขที่คำขอหรือชื่อผู้ยื่นไว้ให้เจ้าหน้าที่ค้นหา"];

type W = { name: string; one?: string; figures?: Widget };
const HERE: Record<string, { site: (w: W) => PageRow[]; home: (w: W) => PageRow[]; about: (w: W) => PageRow[] }> = {
  agency: {
    site: (w) => [
      row("tint", b("hero", { look: "search", motif: "city", title: "วันนี้ต้องการติดต่อเรื่องอะไร", text: `ค้นหาบริการของ${w.name} แล้วยื่นเรื่องทางออนไลน์ได้เลย` }), { width: "full", space: "large" }),
      row("plain", b("services", { look: "tiles", title: "บริการทั้งหมด" })),
      row("deep", b("codebox", CODE), { motif: "lattice", space: "small" }),
      row("plain", b("news", { title: "ข่าวและประกาศ", count: 5 })),
      row("tint", b("faq", { title: "คำถามที่พบบ่อย", items: list(FOLLOW, DRAFT, LOST) })),
      row("plain", b("contact", { title: "ติดต่อเรา" })),
    ],
    home: (w) => [
      row("tint", b("hero", { look: "split", motif: "city", title: w.name, text: "งานที่รอดำเนินการและเรื่องของประชาชนอยู่ในหน้าเดียว", buttons: [go("work", "ไปที่งานของฉัน"), go("cases", "ค้นหาเรื่อง")] })),
      row("plain", [b("worklist", {}, 8), b("kpi", {}, 4)]), row("plain", b("services", { look: "tiles", title: "เปิดเรื่องแทนผู้มาติดต่อ" })), row("plain", b("news", { title: "ข่าวภายใน", count: 4 })),
    ],
    about: (w) => [row("plain", b("beside", { motif: "people", title: `เกี่ยวกับ${w.name}`, text: "เขียนแนะนำหน่วยงานสั้น ๆ ว่าดูแลเรื่องใด ให้บริการใคร และพื้นที่ใดบ้าง\n\n- ภารกิจหลัก\n- กลุ่มผู้รับบริการ\n- กฎหมายหรือประกาศที่เกี่ยวข้อง" })), row("tint", b("contact", { title: "มาที่สำนักงาน" }))],
  },
  grants: {
    site: (w) => [
      row("deep", b("hero", { look: "split", motif: "fields", title: "เงินทุนสำหรับโครงการที่ทำให้ชุมชนดีขึ้น", text: `${w.name}เปิดรับข้อเสนอโครงการทางออนไลน์ ตั้งแต่ยื่นคำขอจนถึงรายงานผล`, buttons: [w.one ? go("service", "ยื่นขอรับทุน", w.one) : go("services", "ดูทุนที่เปิดรับ"), go("track", "ติดตามคำขอ")] }), { space: "large" }),
      row("plain", b("services", { look: "list", title: "ทุนที่เปิดรับ", text: "อ่านวัตถุประสงค์และกำหนดเวลาให้ครบก่อนเริ่มกรอก" })),
      row("tint", b("steps", { title: "จากข้อเสนอถึงเงินทุน", items: list(["ยื่นข้อเสนอ", "กรอกแบบฟอร์มและแนบเอกสารโครงการ"], ["ตรวจความครบถ้วน", "เจ้าหน้าที่ขอข้อมูลเพิ่มได้หากยังไม่ครบ"], ["คณะกรรมการพิจารณา", "ให้คะแนนตามเกณฑ์ที่ประกาศ"], ["ทำสัญญาและรับเงิน", "ตามงวดที่ได้รับอนุมัติ"], ["รายงานผล", "ส่งผลงานและหลักฐานการใช้เงิน"]) })),
      row("plain", b("beside", { look: "left", motif: "people", title: "ใครขอรับทุนได้บ้าง", text: "ระบุคุณสมบัติของผู้ขอรับทุนให้ชัดเจน เช่น\n\n- กลุ่มหรือองค์กรชุมชนที่จดแจ้งแล้ว\n- สถาบันการศึกษาและหน่วยงานของรัฐ\n- มีผู้รับผิดชอบโครงการและแผนการใช้เงิน" })),
      ...(w.figures ? [row("deep", w.figures, { motif: "waves" })] : []),
      row("plain", [b("files", { title: "เอกสารประกอบ", items: list(["คู่มือการเขียนข้อเสนอโครงการ"], ["แบบฟอร์มแผนการใช้เงิน"], ["ประกาศหลักเกณฑ์การให้ทุน"]) }, 7), b("codebox", CODE, 5)]),
      row("tint", b("faq", { title: "ก่อนยื่นขอรับทุน", items: list(["ยื่นได้มากกว่าหนึ่งโครงการหรือไม่", "ระบุเงื่อนไขของหน่วยงานที่นี่"], DRAFT, FOLLOW) })),
      row("plain", b("contact", { title: "ปรึกษาก่อนยื่น" })),
    ],
    home: (w) => [
      row("deep", b("hero", { look: "split", motif: "fields", title: w.name, text: "ตรวจข้อเสนอ ให้คะแนน และติดตามโครงการที่ได้รับทุน", buttons: [go("work", "ข้อเสนอที่รอฉัน")] })),
      row("plain", [b("kpi", {}, 4), b("worklist", {}, 8)]), row("tint", b("steps", { title: "งานในหนึ่งรอบทุน", items: list(["ตรวจเอกสาร", "ขอข้อมูลเพิ่มผ่านระบบ"], ["ให้คะแนน", "ตามเกณฑ์ของรอบ"], ["สรุปผลเสนอคณะกรรมการ"], ["ติดตามรายงาน", "ก่อนจ่ายงวดถัดไป"]) })), row("plain", b("myCases")),
    ],
    about: (w) => [row("tint", b("heading", { title: `เกี่ยวกับ${w.name}`, text: "ทุนนี้ตั้งขึ้นเพื่ออะไร และสนับสนุนงานแบบใด" })), row("plain", b("markdown", { text: "## วัตถุประสงค์\n\nเขียนวัตถุประสงค์ของกองทุน\n\n## เกณฑ์การพิจารณา\n\n- ประโยชน์ต่อชุมชน\n- ความเป็นไปได้ของแผนงาน\n- ความคุ้มค่าของงบประมาณ" }), { width: "text" }), row("plain", b("contact", { title: "สำนักงานกองทุน" }))],
  },
  permits: {
    site: (w) => [
      row("plain", b("hero", { look: "split", motif: "papers", title: "ยื่นขอใบอนุญาต ครบถูกต้องในครั้งเดียว", text: "ดูเอกสารที่ต้องใช้ ยื่นคำขอ และรับแจ้งผลได้จากที่นี่", search: true })),
      row("plain", [b("services", { look: "list", title: "ใบอนุญาตและการรับรอง" }, 8), b("codebox", CODE, 4)]),
      row("tint", b("steps", { title: "ขั้นตอนการขออนุญาต", items: list(["เตรียมเอกสาร", "ตรวจรายการในหน้าของแต่ละใบอนุญาต"], ["ยื่นคำขอ", "ส่งไฟล์แทนเอกสารฉบับกระดาษ"], ["เจ้าหน้าที่ตรวจสอบ", "อาจนัดตรวจสถานที่"], ["รับใบอนุญาต", "ดาวน์โหลดหรือรับที่สำนักงาน"]) })),
      row("plain", b("beside", { motif: "roads", title: "ก่อนเริ่มยื่น", text: "เตรียมสิ่งเหล่านี้ให้พร้อม จะกรอกได้ต่อเนื่อง\n\n- เอกสารแสดงตัวตนของผู้ขอ\n- หลักฐานเกี่ยวกับสถานที่หรือกิจการ\n- หนังสือมอบอำนาจ หากให้ผู้อื่นยื่นแทน" })),
      row("plain", b("files", { title: "แบบฟอร์มและกฎหมายที่เกี่ยวข้อง", items: list(["ตัวอย่างหนังสือมอบอำนาจ"], ["อัตราค่าธรรมเนียม"], ["กฎหมายและประกาศที่เกี่ยวข้อง"]) }), { width: "text" }),
      row("tint", b("faq", { title: "คำถามเรื่องใบอนุญาต", items: list(["ให้ผู้อื่นยื่นแทนได้หรือไม่", "ได้ โดยแนบหนังสือมอบอำนาจและเอกสารแสดงตัวตนของทั้งสองฝ่าย"], ["ต่ออายุใบอนุญาตต้องทำเมื่อใด", "ระบุช่วงเวลาที่ให้ต่ออายุได้ของแต่ละใบอนุญาต"], FOLLOW) })),
      row("deep", b("contact", { title: `ติดต่อ${w.name}` }), { motif: "grid", space: "small" }),
    ],
    home: (w) => [
      row("tint", b("hero", { look: "split", motif: "papers", title: w.name, text: "ตรวจคำขอ นัดตรวจสถานที่ และออกใบอนุญาต", buttons: [go("work", "คำขอที่รอตรวจ"), go("cases", "ค้นหาใบอนุญาต")] })),
      row("plain", b("worklist")), row("plain", [b("services", { look: "list", title: "รับคำขอที่เคาน์เตอร์" }, 8), b("kpi", {}, 4)]), row("plain", b("activities", { title: "นัดตรวจสถานที่" })),
    ],
    about: () => [row("plain", b("heading", { title: "สิทธิของผู้ขออนุญาต", text: "สิ่งที่ผู้ยื่นคำขอควรรู้" })), row("plain", b("markdown", { text: "## ระยะเวลาพิจารณา\n\nระบุระยะเวลาตามคู่มือสำหรับประชาชนของแต่ละใบอนุญาต\n\n## หากไม่เห็นด้วยกับผลการพิจารณา\n\nระบุวิธีและกำหนดเวลายื่นอุทธรณ์" }), { width: "text" }), row("tint", b("contact", { title: "สอบถามเพิ่มเติม" }))],
  },
  complaints: {
    site: (w) => [
      row("picture", b("hero", { look: "picture", motif: "roads", title: "พบปัญหาในพื้นที่ แจ้งเราได้ทันที", text: "ถนนชำรุด ไฟดับ น้ำท่วม หรือเรื่องที่ต้องการความช่วยเหลือ ส่งพร้อมรูปถ่ายและที่ตั้งได้", buttons: [w.one ? go("service", "แจ้งเรื่อง", w.one) : go("services", "แจ้งเรื่อง"), go("track", "ดูเรื่องที่แจ้งไว้")] }), { motif: "roads", space: "large" }),
      row("plain", b("services", { look: "tiles", title: "เลือกเรื่องที่ต้องการแจ้ง" })),
      row("tint", b("steps", { title: "หลังจากแจ้งแล้ว", items: list(["รับเรื่อง", "ได้รหัสสำหรับติดตามทันที"], ["ส่งต่อผู้รับผิดชอบ", "หน่วยงานในพื้นที่รับไปดำเนินการ"], ["แจ้งผล", "ดูผลและรูปหลังแก้ไขได้จากรหัสเดิม"]) })),
      ...(w.figures ? [row("plain", w.figures)] : []),
      row("deep", b("codebox", { title: "ดูเรื่องที่แจ้งไว้", text: CODE.text }), { space: "small" }),
      row("plain", b("faq", { title: "ข้อสงสัยเรื่องการแจ้ง", items: list(["ข้อมูลของผู้แจ้งจะถูกเปิดเผยหรือไม่", "ระบุแนวทางการคุ้มครองข้อมูลของผู้แจ้งเรื่อง"], ["แจ้งแทนผู้อื่นได้หรือไม่", "ได้ โปรดให้ช่องทางติดต่อผู้เดือดร้อนไว้ด้วย เพื่อให้เจ้าหน้าที่ประสานงานได้"], LOST) })),
      row("tint", b("contact", { title: "เหตุเร่งด่วน ติดต่อโดยตรง", text: `กรณีอันตรายต่อชีวิต โทรแจ้งหน่วยฉุกเฉินก่อน แล้วจึงแจ้ง${w.name}` })),
    ],
    home: (w) => [
      row("picture", b("hero", { look: "picture", motif: "roads", title: "เรื่องที่ประชาชนรออยู่", text: w.name, buttons: [go("work", "รับเรื่องถัดไป")] }), { motif: "roads" }),
      row("plain", [b("kpi", {}, 4), b("worklist", {}, 8)]), row("plain", b("services", { look: "tiles", title: "บันทึกเรื่องที่รับทางโทรศัพท์" })), row("tint", b("contact", { title: "ผู้ประสานงานในพื้นที่", items: list(["หน่วยปฏิบัติการ", "ระบุพื้นที่ที่ดูแลและเวลาทำการ"], ["ฝ่ายสาธารณูปโภค", "ไฟฟ้า ประปา ทางเท้า"], ["ฝ่ายช่วยเหลือผู้เดือดร้อน", "ที่พัก เครื่องอุปโภคบริโภค"]) })),
    ],
    about: (w) => [row("tint", b("beside", { motif: "people", title: "เรื่องของคุณไปที่ไหน", text: `${w.name}รับเรื่องแล้วส่งต่อให้ผู้รับผิดชอบโดยตรง\n\n- ทุกเรื่องมีผู้รับผิดชอบ\n- ติดตามได้ตั้งแต่วันแรก\n- เจ้าหน้าที่สอบถามเพิ่มเติมได้ในหน้าเดียวกัน` })), row("plain", b("contact", { title: "ช่องทางอื่น" }))],
  },
  budget: {
    site: (w) => [
      row("plain", b("hero", { look: "split", motif: "ledger", title: "จัดทำคำของบประมาณและติดตามแผนงาน", text: `ระบบของ${w.name}สำหรับหน่วยงานที่เสนอคำขอ รายงานผล และดูภาพรวมของปี`, buttons: [w.one ? go("service", "เริ่มทำคำขอ", w.one) : go("services", "ดูรายการที่เปิดรับ"), go("news", "ปฏิทินและหนังสือเวียน")] })),
      row("tint", b("steps", { title: "ปฏิทินงบประมาณ", text: "แก้ชื่อช่วงเวลาให้ตรงกับหนังสือเวียนของปีนี้", items: list(["เปิดรับคำขอ", "หน่วยงานกรอกแผนงานและวงเงิน"], ["ตรวจและปรับปรุง", "เจ้าหน้าที่ส่งกลับให้แก้ไขได้"], ["พิจารณาจัดสรร", "คณะกรรมการพิจารณาตามลำดับความสำคัญ"], ["แจ้งผล", "หน่วยงานรับทราบวงเงิน"], ["รายงานรายไตรมาส", "ผลงานและผลการเบิกจ่าย"]) }), { space: "small" }),
      row("plain", [b("services", { look: "list", title: "รายการที่เปิดรับ" }, 7), b("files", { title: "คู่มือและแบบฟอร์ม", items: list(["หลักเกณฑ์การจัดทำคำของบประมาณ"], ["แบบแจกแจงรายการค่าใช้จ่าย"], ["บัญชีราคามาตรฐาน"]) }, 5)]),
      ...(w.figures ? [row("deep", w.figures, { motif: "grid" })] : []),
      row("plain", b("news", { title: "หนังสือเวียนและประกาศ", count: 5 })),
      row("tint", b("contact", { title: "ผู้ประสานงาน", items: list(["ด้านแผนงาน", "ระบุชื่อและเรื่องที่ดูแล"], ["ด้านงบประมาณ", "ระบุชื่อและเรื่องที่ดูแล"], ["ด้านการใช้งานระบบ", "ระบุชื่อและเรื่องที่ดูแล"]) })),
    ],
    home: (w) => [
      row("deep", b("heading", { title: w.name, text: "คำขอ การจัดสรร และรายงานผลของปีนี้" }), { motif: "grid", space: "small" }),
      row("plain", [b("newCase", {}, 5), b("worklist", {}, 7)]), row("plain", b("myCases")), row("tint", b("steps", { title: "ปฏิทินของปีนี้", items: list(["เปิดรับคำขอ"], ["ตรวจและปรับปรุง"], ["พิจารณาจัดสรร"], ["รายงานรายไตรมาส"]) })), row("plain", b("news", { title: "หนังสือเวียน", count: 4 })),
    ],
    about: () => [row("plain", b("beside", { motif: "ledger", title: "หลักเกณฑ์การจัดสรร", text: "สรุปหลักเกณฑ์ที่ใช้พิจารณาคำขอ\n\n1. ความสอดคล้องกับแผนระดับชาติ\n2. ความพร้อมในการดำเนินงาน\n3. ผลลัพธ์ที่วัดได้" })), row("tint", b("files", { title: "เอกสารอ้างอิง", items: list(["แผนปฏิบัติราชการ"], ["ระเบียบที่เกี่ยวข้อง"]) }))],
  },
  internal: {
    site: (w) => [
      row("deep", b("hero", { look: "search", motif: "people", title: "ให้ช่วยเรื่องอะไรดี", text: `บริการของ${w.name}สำหรับบุคลากร ตั้งแต่เบิกพัสดุ แจ้งซ่อม ไปจนถึงจองห้องประชุม` }), { width: "full" }),
      row("plain", b("services", { look: "tiles", title: "เรื่องที่ขอได้" })),
      row("tint", [b("news", { title: "ประกาศถึงบุคลากร", count: 4 }, 7), b("codebox", { title: "ดูคำขอของฉัน", text: "กรอกรหัสที่ได้รับตอนส่งคำขอ" }, 5)]),
      row("plain", b("contact", { title: "ใครดูแลเรื่องไหน", items: list(["งานอาคารสถานที่", "แจ้งซ่อม ห้องประชุม ยานพาหนะ"], ["งานพัสดุ", "เบิกวัสดุ ครุภัณฑ์"], ["งานบุคคล", "การลา สวัสดิการ หนังสือรับรอง"], ["งานเทคโนโลยี", "คอมพิวเตอร์ บัญชีผู้ใช้ อินเทอร์เน็ต"]) })),
    ],
    home: (w) => [
      row("tint", b("greeting", { title: "สวัสดี" }), { space: "small" }), row("plain", b("services", { look: "tiles", title: `ขอใช้บริการ${w.name}` })), row("plain", [b("myCases", {}, 7), b("worklist", {}, 5)]),
      row("deep", b("banner", { look: "call", title: "มีเรื่องที่ไม่อยู่ในรายการ", text: "ติดต่อผู้ดูแลระบบเพื่อขอเพิ่มบริการใหม่", buttons: [go("news", "อ่านประกาศล่าสุด")] }), { space: "small" }), row("plain", b("files", { title: "คู่มือและระเบียบ", items: list(["ระเบียบการลา"], ["คู่มือการเบิกพัสดุ"]) })),
    ],
    about: (w) => [row("tint", b("beside", { motif: "people", title: `ทีม${w.name}`, text: "แนะนำทีมงาน เวลาทำการ และเรื่องที่ช่วยได้" })), row("plain", b("faq", { title: "ถามกันบ่อย", items: list(["ขอแทนเพื่อนร่วมงานได้หรือไม่", "ระบุเงื่อนไขของหน่วยงานที่นี่"], DRAFT) }))],
  },
};

const thai = (x?: Text) => (x ? part(x, "th") || part(x, "en") : "");
function wordsFor(app: PageApp, services: Known): W {
  return { name: thai(app.name) || "หน่วยงาน", one: services.length === 1 ? services[0].process : undefined,
    figures: services.length ? b("figures", { title: "ผลการให้บริการ", items: [{ ref: services[0].process, count: "received", title: "คำขอที่ได้รับ" }, { ref: services[0].process, count: "finished", title: "ดำเนินการเสร็จแล้ว" }, { ref: services[0].process, count: "days", title: "ใช้เวลาโดยทั่วไป" }] }) : undefined };
}
const screenOf = (key: string, name: string, rows: PageRow[]): Screen => ({ key, name, kind: "portal", layout: { rows } });
const has = (r: PageRow[]) => r.filter((x) => x.cols.length);

/** The rows of the first page of a template, without anything of an older page. */
export const templateRows = (key: string, use: PageUse, app: PageApp, services: Known = []): PageRow[] => has((HERE[key] ?? HERE.agency)[use](wordsFor(app, services)));

/**
 * The pages of a template for an app. for: "site" is the page for everyone,
 * with a page about the agency beside it; "home" is the first page of the app
 * for its staff. old: the page there was; what was written in it stays where
 * the new one has a place for it, and follows at the end where it has none.
 */
export function makePages(key: string, app: PageApp, o: { for: PageUse; services?: Known; old?: Screen | null }): PageMade {
  const tpl = siteTemplates.find((x) => x.key === key) ?? siteTemplates[0], w = wordsFor(app, o.services ?? []), rows = templateRows(tpl.key, o.for, app, o.services);
  const first = screenOf(o.old?.key ?? `${app.key}-${o.for === "site" ? "site" : "home"}`, o.old?.name || `${w.name} ${o.for === "site" ? "หน้าแรกของเว็บไซต์" : "หน้าแรก"}`, o.old ? keepWords(o.old.layout.rows, rows, app, o.services) : rows);
  return { home: o.old ? { ...o.old, ...first } : first, pages: o.for === "site" ? [screenOf(`${app.key}-about`, "เกี่ยวกับเรา", HERE[tpl.key].about(w))] : [], theme: tpl.theme };
}

/** Whom a page is made for: one that shows the work of a person is for staff. */
const OF_STAFF = new Set(["worklist", "kpi", "myCases", "newCase", "greeting", "activities", "list", "tile", "dashboard", "documents"]);
export const toUse = (s: Pick<Screen, "layout" | "roles">): PageUse => (s.layout.rows.some((r) => r.cols.some((c) => OF_STAFF.has(c.widget))) || s.roles?.length ? "home" : "site");

// ---- keeping what was written
const WORDS = ["title", "titleEn", "text", "textEn"] as const;
type Said = Partial<Record<(typeof WORDS)[number], string>> & { url?: string; image?: FileRef; file?: FileRef; phone?: string; email?: string; ref?: string; icon?: string; hide?: boolean };
/** Every sentence the templates bring for this app: these are examples, not somebody's work. */
export function examples(app: PageApp, services: Known = []): Set<string> {
  const out = new Set<string>(), take = (x: Said) => WORDS.forEach((k) => x[k] && out.add(x[k]!));
  // with one service and with several the pages differ: both are examples
  for (const known of [services, []]) for (const t of siteTemplates) for (const r of [...templateRows(t.key, "site", app, known), ...templateRows(t.key, "home", app, known), ...HERE[t.key].about(wordsFor(app, known)), ...sectionSamples.flatMap((s) => s.make())])
    for (const c of r.cols) { take(c); c.items?.forEach(take); c.buttons?.forEach(take); }
  return out;
}
const twin = (w: Widget) => (["heading", "greeting"].includes(w.widget) ? "hero" : w.widget);
/** Blocks that show something somebody chose, and are worth keeping without a word. */
const CHOSEN = new Set(["list", "tile", "dashboard", "documents", "iframe", "activities"]);

export function keepWords(old: PageRow[], made: PageRow[], app: PageApp, services: Known = []): PageRow[] {
  const sample = examples(app, services), own = (x: Said) => WORDS.some((k) => x[k] && !sample.has(x[k]!)) || !!(x.image || x.file || x.phone || x.email);
  const worth = (w: Widget) => own(w) || !!w.items?.some((x) => own(x) || !!x.url || !!x.hide || !!x.icon) || !!w.buttons?.some((x) => own(x) || !!x.url) || (CHOSEN.has(w.widget) && !!(w.ref || w.url || w.docs));
  const left = old.flatMap((r) => r.cols).filter(worth);
  const take = (w: Widget) => { let i = left.findIndex((x) => x.widget === w.widget); if (i < 0) i = left.findIndex((x) => twin(x) === twin(w)); return i < 0 ? undefined : left.splice(i, 1)[0]; };
  const out = made.map((r) => ({ ...r, cols: r.cols.map((w) => {
    const o = take(w);
    if (!o) return w;
    const n: Widget = { ...w };
    // the two languages of a text belong together: a Thai example must not stand beside an own English one
    for (const [th, en] of [["title", "titleEn"], ["text", "textEn"]] as const) if ([o[th], o[en]].some((x) => x && !sample.has(x))) { n[th] = o[th] && !sample.has(o[th]!) ? o[th] : undefined; n[en] = o[en]; }
    if (o.image) { n.image = o.image; n.alt = o.alt; }
    if (o.items?.some((x) => own(x) || x.url || x.hide || x.icon)) n.items = o.items;
    if (o.buttons?.some((x) => own(x) || x.url)) n.buttons = o.buttons;
    for (const k of ["roles", "from", "until", "ref", "url", "docs", "source", "panel", "figure"] as const) if (o[k] !== undefined) (n as Record<string, unknown>)[k] = o[k];
    return n;
  }) }));
  const stay = new Set(left);
  // what has no place in the new page follows at its end, as it stood
  return [...out, ...old.map((r): PageRow => ({ ...r, ground: r.ground ?? "plain", cols: r.cols.filter((c) => stay.has(c)) })).filter((r) => r.cols.length)];
}

// ---- ready sections, for the gallery of the page editor
export type SectionSample = { key: string; /** English; t() gives the Thai */ name: string; group: "Beginning" | "Services" | "Telling" | "Turning to us" | "Work of staff"; make: () => PageRow[] };
export const sectionSamples: SectionSample[] = [
  { key: "hero-split", name: "Words beside a drawing", group: "Beginning", make: () => [row("tint", b("hero", { look: "split", motif: "city", title: "หัวข้อใหญ่ของหน้านี้", text: "บอกสั้น ๆ ว่าที่นี่ช่วยเรื่องอะไร และเหมาะกับใคร", buttons: [go("services", "ดูบริการ")] }))] },
  { key: "hero-search", name: "Search in the middle", group: "Beginning", make: () => [row("tint", b("hero", { look: "search", motif: "city", title: "ต้องการทำเรื่องอะไร", text: "พิมพ์ชื่อบริการหรือคำที่เกี่ยวข้อง" }), { width: "full" })] },
  { key: "hero-picture", name: "Words over a picture", group: "Beginning", make: () => [row("picture", b("hero", { look: "picture", title: "หัวข้อใหญ่บนภาพ", text: "เลือกภาพของหน่วยงานได้ที่ด้านข้าง", buttons: [go("services", "เริ่มยื่นเรื่อง")] }), { motif: "city", space: "large" })] },
  { key: "tiles", name: "Services with drawings", group: "Services", make: () => [row("plain", b("services", { look: "tiles", title: "บริการของเรา" }))] },
  { key: "list", name: "Services as a list", group: "Services", make: () => [row("plain", b("services", { look: "list", title: "บริการที่เปิดรับ" }))] },
  { key: "code", name: "Services and the box for a code", group: "Services", make: () => [row("plain", [b("services", { look: "list", title: "บริการที่เปิดรับ" }, 8), b("codebox", CODE, 4)])] },
  { key: "codebox", name: "Following a request", group: "Services", make: () => [row("deep", b("codebox", CODE), { space: "small", motif: "lattice" })] },
  { key: "steps", name: "Steps", group: "Telling", make: () => [row("tint", b("steps", { title: "ขั้นตอน", items: list(["ขั้นตอนแรก", "สิ่งที่ผู้ขอต้องทำ"], ["ขั้นตอนต่อมา", "สิ่งที่หน่วยงานดำเนินการ"], ["ขั้นตอนสุดท้าย", "ผลที่ได้รับ"]) }))] },
  { key: "beside", name: "Words beside a picture", group: "Telling", make: () => [row("plain", b("beside", { motif: "people", title: "เรื่องที่อยากบอก", text: "เขียนรายละเอียดที่นี่ ใส่รูปหรือเลือกภาพวาดได้ที่ด้านข้าง" }))] },
  { key: "figures", name: "Live figures", group: "Telling", make: () => [row("plain", b("figures", { title: "ผลการให้บริการ", items: [{ count: "received", title: "คำขอที่ได้รับ" }, { count: "finished", title: "ดำเนินการเสร็จแล้ว" }, { count: "days", title: "ใช้เวลาโดยทั่วไป" }] }))] },
  { key: "news", name: "News", group: "Telling", make: () => [row("plain", b("news", { title: "ข่าวและประกาศ", count: 5 }))] },
  { key: "text", name: "Text", group: "Telling", make: () => [row("plain", b("markdown", { text: "## หัวข้อ\n\nเขียนเนื้อหาที่นี่" }), { width: "text" })] },
  { key: "picture", name: "Wide picture", group: "Telling", make: () => [row("plain", b("image", { motif: "fields" }))] },
  { key: "faq", name: "Questions and answers", group: "Turning to us", make: () => [row("tint", b("faq", { title: "คำถามที่พบบ่อย", items: list(FOLLOW, DRAFT) }))] },
  { key: "files", name: "Files to load", group: "Turning to us", make: () => [row("plain", b("files", { title: "เอกสารและแบบฟอร์ม", items: list(["ชื่อเอกสาร"]) }))] },
  { key: "contact", name: "Contact", group: "Turning to us", make: () => [row("plain", b("contact", { title: "ติดต่อเรา" }))] },
  { key: "logos", name: "Logos", group: "Turning to us", make: () => [row("plain", b("logos", { title: "ร่วมดำเนินงานกับ", items: list(["หน่วยงานที่หนึ่ง"], ["หน่วยงานที่สอง"], ["หน่วยงานที่สาม"]) }), { space: "small" })] },
  { key: "call", name: "Call to do something", group: "Turning to us", make: () => [row("deep", b("banner", { look: "call", title: "พร้อมยื่นเรื่องแล้วหรือยัง", text: "เตรียมเอกสารให้ครบ แล้วเริ่มได้เลย", buttons: [go("services", "เริ่มยื่นเรื่อง")] }), { space: "small", motif: "waves" })] },
  { key: "work", name: "My work and figures", group: "Work of staff", make: () => [row("plain", [b("worklist", {}, 8), b("kpi", {}, 4)])] },
  { key: "mine", name: "New case and my cases", group: "Work of staff", make: () => [row("plain", [b("newCase", {}, 5), b("myCases", {}, 7)])] },
];
