// A privacy notice to begin with: what the law asks a notice to say, with
// places in square brackets that only the office can fill in.
import { part, type Text } from "@lowcode/core/text";

const both = (th: string, en: string) => ({ th, en });

/** The model text for an app of an organisation; without its name there is one more place to fill in. */
export function modelNotice(app: Text, org?: string): { title: Text; body: Text } {
  const a = { th: part(app, "th") || "[ชื่อแอป]", en: part(app, "en") || part(app, "th") || "[name of the app]" }, o = { th: org || "[ชื่อหน่วยงาน]", en: org || "[name of the organisation]" };
  return {
    title: both("ประกาศความเป็นส่วนตัว", "Privacy notice"),
    body: both(`${o.th} เป็นผู้ควบคุมข้อมูลส่วนบุคคลที่เก็บใน "${a.th}"

## ข้อมูลที่เก็บ
- ชื่อและข้อมูลติดต่อของผู้ยื่นและผู้เกี่ยวข้อง
- ข้อมูลและเอกสารที่กรอกหรือแนบมากับเรื่อง
- บันทึกการใช้งานและการพิจารณา

## ใช้เพื่ออะไร
ใช้รับเรื่อง ตรวจสอบ พิจารณา และแจ้งผล ตามอำนาจหน้าที่ของหน่วยงานตาม [ชื่อกฎหมายหรือระเบียบ]

## เก็บนานเท่าใด
เก็บไว้ [จำนวนปี] ปีหลังเรื่องสิ้นสุด แล้วลบหรือทำลาย

## เปิดเผยให้ใคร
เฉพาะเจ้าหน้าที่ที่มีหน้าที่ในเรื่อง และหน่วยงานที่กฎหมายกำหนด

## สิทธิของคุณ
ขอดู ขอสำเนา ขอแก้ไข ขอลบ ขอระงับการใช้ คัดค้าน หรือถอนความยินยอมได้ และร้องเรียนต่อคณะกรรมการคุ้มครองข้อมูลส่วนบุคคลได้

## ติดต่อ
[ชื่อหรือตำแหน่งผู้รับผิดชอบ] โทร. [หมายเลขโทรศัพท์] อีเมล [อีเมล]`, `${o.en} is the controller of the personal data kept in "${a.en}".

## What is kept
- Names and contact details of who applies and who is concerned
- What is filled in or attached to a case
- Records of use and of decisions

## What it is used for
To receive, check and decide on cases and to tell the result, under the duties of the organisation by [name of the law or rule].

## How long it is kept
For [number of years] years after the case ends. Then it is deleted or destroyed.

## Who receives it
Only staff who work on the case, and bodies the law names.

## Your rights
You may ask to see, copy, correct or delete your data, restrict or object to its use, or take back a consent. You may complain to the Personal Data Protection Committee.

## Contact
[person or office responsible], telephone [number], e-mail [address]`),
  };
}

/** The places nobody has filled in yet; a link in the text is not one. */
export const openPlaces = (body: Text | undefined): string[] =>
  [...new Set([part(body, "th"), part(body, "en")].flatMap((s) => [...s.matchAll(/\[([^\][\n]+)\](?!\()/g)].map((m) => m[1])))];
