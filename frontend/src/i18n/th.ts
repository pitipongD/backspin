// Thai is the default locale (UX specification section 6). Strings are resource keys, never hard-coded in components.
// English is added as a second dictionary with the same keys when copy is approved.
export const th = {
  "app.title": "TENNIS ONE",
  "app.status": "โครงโปรเจกต์ (ยังไม่มีฟีเจอร์)",
} as const;

export type MessageKey = keyof typeof th;

export function t(key: MessageKey): string {
  return th[key];
}
