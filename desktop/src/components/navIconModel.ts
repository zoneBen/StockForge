export type NavIconName =
  | 'dashboard'
  | 'todo'
  | 'bell'
  | 'import'
  | 'export'
  | 'cart'
  | 'truck'
  | 'return'
  | 'tag'
  | 'shop'
  | 'receipt'
  | 'calendar'
  | 'search'
  | 'swap'
  | 'audit'
  | 'layers'
  | 'tool'
  | 'factory'
  | 'users'
  | 'warehouse'
  | 'grid'
  | 'wallet'
  | 'money'
  | 'book'
  | 'list'
  | 'chart'
  | 'printer'
  | 'building'
  | 'shield'
  | 'settings'
  | 'dot';

export const NAV_ICON_PATHS: Record<NavIconName, string[]> = {
  dashboard: ['M4 4h6v6H4z', 'M14 4h6v6h-6z', 'M4 14h6v6H4z', 'M14 14h6v6h-6z'],
  todo: ['M5 3h14v18H5z', 'M8 8l2 2 4-4', 'M8 14h8', 'M8 18h6'],
  bell: [
    'M6 9a6 6 0 0 1 12 0c0 4 1.5 5 2 6H4c.5-1 2-2 2-6Z',
    'M10 19a2 2 0 0 0 4 0',
  ],
  import: ['M12 3v11', 'm7 10 5 5 5-5', 'M5 21h14'],
  export: ['M12 21V10', 'm7 14 5-5 5 5', 'M5 3h14'],
  cart: ['M3 4h2l2.5 12h11L21 7H6', 'M9 20h.01', 'M18 20h.01'],
  truck: ['M3 7h11v10H3z', 'M14 10h4l3 3v4h-7z', 'M7 20h.01', 'M18 20h.01'],
  return: ['M9 7 4 12l5 5', 'M4 12h10a5 5 0 0 1 0 10h-3'],
  tag: ['M20 13 13 20 3 10V3h7l10 10Z', 'M7.5 7.5h.01'],
  shop: ['M4 9h16l-1-5H5L4 9Z', 'M5 9v11h14V9', 'M9 20v-6h6v6'],
  receipt: ['M6 3h12v18l-2-1.5-2 1.5-2-1.5-2 1.5L6 21V3Z', 'M9 8h6', 'M9 12h6'],
  calendar: ['M4 5h16v16H4z', 'M8 3v4', 'M16 3v4', 'M4 10h16'],
  search: ['M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14Z', 'm20 20-4-4'],
  swap: ['M4 8h16l-4-4', 'M20 16H4l4 4'],
  audit: ['M5 3h14v18H5z', 'M9 8h6', 'M9 12h6', 'M9 16h4'],
  layers: ['m12 3 9 5-9 5-9-5 9-5Z', 'm3 12 9 5 9-5', 'm3 16 9 5 9-5'],
  tool: [
    'M14.7 6.3a4 4 0 0 0-5 5L4 17l3 3 5.7-5.7a4 4 0 0 0 5-5l-3 3-3-3 3-3Z',
  ],
  factory: ['M3 21V9l5 3V9l5 3V9l5 3v9H3Z', 'M7 21v-4h3v4', 'M14 21v-4h3v4'],
  users: [
    'M9 5a3 3 0 1 0 0 6 3 3 0 0 0 0-6Z',
    'M3 21v-2a6 6 0 0 1 12 0v2',
    'M16 5a3 3 0 0 1 0 6',
    'M21 21v-2a5 5 0 0 0-4-5',
  ],
  warehouse: ['m3 11 9-8 9 8', 'M5 10v11h14V10', 'M9 21v-6h6v6'],
  grid: ['M4 4h6v6H4z', 'M14 4h6v6h-6z', 'M4 14h6v6H4z', 'M14 14h6v6h-6z'],
  wallet: ['M3 6h18v13H3z', 'M3 10h18', 'M17 14h.01'],
  money: ['M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18Z', 'M9 9h6', 'M9 15h6', 'M12 7v10'],
  book: ['M4 5a2 2 0 0 1 2-2h14v18H6a2 2 0 0 0-2 2V5Z', 'M4 19h16'],
  list: ['M8 6h13', 'M8 12h13', 'M8 18h13', 'M3 6h.01', 'M3 12h.01', 'M3 18h.01'],
  chart: ['M4 20V10', 'M10 20V4', 'M16 20v-7', 'M22 20V7'],
  printer: ['M6 9V3h12v6', 'M3 9h18v8H3z', 'M6 17h12v4H6z'],
  building: [
    'M4 21V4h10v17',
    'M14 9h6v12',
    'M7 8h4',
    'M7 12h4',
    'M7 16h4',
    'M17 13h1',
    'M17 17h1',
  ],
  shield: ['M12 3 20 6v6c0 5-4 8-8 9-4-1-8-4-8-9V6l8-3Z', 'm9 12 2 2 4-4'],
  settings: [
    'M12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6Z',
    'M19.4 15a1.7 1.7 0 0 0 .3 1.9l.1.1-2.1 2.1-.1-.1a1.7 1.7 0 0 0-1.9-.3 1.7 1.7 0 0 0-1 1.6V21h-3v-.1a1.7 1.7 0 0 0-1-1.6 1.7 1.7 0 0 0-1.9.3l-.1.1-2.1-2.1.1-.1A1.7 1.7 0 0 0 4.6 15a1.7 1.7 0 0 0-1.6-1H3v-3h.1a1.7 1.7 0 0 0 1.6-1 1.7 1.7 0 0 0-.3-1.9l-.1-.1 2.1-2.1.1.1a1.7 1.7 0 0 0 1.9.3 1.7 1.7 0 0 0 1-1.6V3h3v.1a1.7 1.7 0 0 0 1 1.6 1.7 1.7 0 0 0 1.9-.3l.1-.1 2.1 2.1-.1.1a1.7 1.7 0 0 0-.3 1.9 1.7 1.7 0 0 0 1.6 1H21v3h-.1a1.7 1.7 0 0 0-1.5 1Z',
  ],
  dot: ['M12 10a2 2 0 1 0 0 4 2 2 0 0 0 0-4Z'],
};
