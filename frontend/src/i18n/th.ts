// Thai is the default locale (UX specification section 6). Strings are resource keys, never hard-coded in components.
// English is added as a second dictionary with the same keys when copy is approved.
export const th = {
  "app.title": "BACKSPIN",
  "app.skip": "ข้ามไปยังเนื้อหาหลัก",
  "notice.sample": "ข้อมูลในหน้านี้เป็นตัวอย่างเพื่อออกแบบ ยังไม่ใช่สนามและราคาจริง",

  "hero.title": "เลือกสนาม เลือกเวลา แล้วลงสนามได้เลย",
  "hero.lead": "ดูช่วงเวลาว่างของสนามเทนนิส เปรียบเทียบพื้นสนามและราคา ก่อนตัดสินใจจอง",
  "hero.cta": "ดูสนามที่ว่าง",
  "hero.courtLabel": "ภาพสนามเทนนิสมองจากด้านบน",

  "explore.title": "สนามที่ว่างตามเวลาที่คุณเลือก",
  "filter.day": "วัน",
  "filter.window": "ช่วงเวลา",
  "filter.surface": "พื้นสนาม",
  "window.morning": "เช้า 06:00–11:00",
  "window.afternoon": "บ่าย 12:00–16:00",
  "window.evening": "เย็น 17:00–21:00",
  "surface.all": "ทั้งหมด",
  "surface.hard": "ฮาร์ดคอร์ท",
  "surface.clay": "ดินอัด",
  "surface.turf": "หญ้าเทียม",
  "venue.indoor": "ในร่ม",
  "venue.outdoor": "กลางแจ้ง",
  "venue.from": "เริ่มต้น {price} ต่อชั่วโมง",
  "venue.courts": "{n} สนาม",
  "slot.free": "ว่าง {n}",
  "slot.full": "เต็ม",
  "slot.fullAria": "{time} น. เต็มแล้ว",
  "slot.freeAria": "{time} น. ว่าง {n} สนาม",
  "slots.label": "ช่วงเวลาของ {venue}",

  "empty.title": "ไม่พบสนามตามตัวกรองนี้",
  "empty.body": "ลองเลือกพื้นสนามเป็น “ทั้งหมด” หรือเปลี่ยนช่วงเวลา",
  "empty.reset": "ล้างตัวกรองพื้นสนาม",

  "pick.summary": "คุณเลือก {venue} {day} เวลา {time} น.",
  "pick.check": "ตรวจสอบราคา",
  "pick.disabledWhy": "ระบบคำนวณราคายังไม่เปิดใช้งาน ราคาจริงจะมาจากเซิร์ฟเวอร์เท่านั้น",
  "pick.clear": "ยกเลิกการเลือก",

  "footer.note": "BACKSPIN ตลาดสนามเทนนิสสำหรับผู้เล่น เจ้าของสนาม และผู้จัดการแข่งขันในประเทศไทย",
} as const;

export type MessageKey = keyof typeof th;

export function t(key: MessageKey, params?: Record<string, string | number>): string {
  let text: string = th[key];
  if (params) {
    for (const [name, value] of Object.entries(params)) {
      text = text.replace(`{${name}}`, String(value));
    }
  }
  return text;
}
