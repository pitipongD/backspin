// Fictional sample data for design review only. Real availability and prices come from the server.
export type Surface = "hard" | "clay" | "turf";

export interface SampleVenue {
  id: string;
  name: string;
  area: string;
  surface: Surface;
  indoor: boolean;
  courts: number;
  fromSatang: number;
}

export const sampleVenues: SampleVenue[] = [
  { id: "v1", name: "ลานเทนนิสซอยสาม", area: "ลาดพร้าว กรุงเทพฯ", surface: "hard", indoor: false, courts: 4, fromSatang: 25000 },
  { id: "v2", name: "คอร์ทริมคลอง", area: "บางนา กรุงเทพฯ", surface: "clay", indoor: false, courts: 3, fromSatang: 32000 },
  { id: "v3", name: "สนามร่มไม้ในร่ม", area: "รัชดาภิเษก กรุงเทพฯ", surface: "hard", indoor: true, courts: 6, fromSatang: 45000 },
  { id: "v4", name: "ดอยสุเทพเทนนิสคลับ", area: "เมือง เชียงใหม่", surface: "turf", indoor: false, courts: 2, fromSatang: 28000 },
  { id: "v5", name: "แบ็คไลน์ ศรีนครินทร์", area: "ศรีนครินทร์ สมุทรปราการ", surface: "hard", indoor: true, courts: 5, fromSatang: 40000 },
];

export const windows = {
  morning: [6, 7, 8, 9, 10],
  afternoon: [12, 13, 14, 15],
  evening: [17, 18, 19, 20],
} as const;
export type WindowKey = keyof typeof windows;

// Deterministic pseudo-availability so the prototype looks stable between renders.
export function sampleFreeCourts(venue: SampleVenue, dayIso: string, hour: number): number {
  let h = 2166136261;
  for (const ch of `${venue.id}${dayIso}${hour}`) {
    h = Math.imul(h ^ ch.charCodeAt(0), 16777619);
  }
  const free = Math.abs(h) % (venue.courts + 2) - 1;
  return Math.max(0, Math.min(venue.courts, free));
}
