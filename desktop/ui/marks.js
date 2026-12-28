// The pictures of workspaces, projects and roles. A chosen one is kept as
// "mark:NAME", an own photo as a data address, and nothing gives the first letter.
import {esc, T} from './data.js';

// name: [colour, drawing, in Persian, in English]
export const MARKS = {
  globe:[0, '<circle cx="12" cy="12" r="9"/><ellipse cx="12" cy="12" rx="4" ry="9"/><path d="M3 12h18"/>', 'کرهٔ زمین', 'Globe'],
  store:[1, '<path d="M4 10v10h16V10M3 10l2-6h14l2 6zM10 20v-6h4v6"/>', 'فروشگاه', 'Shop'],
  code:[2, '<path d="M8 7l-5 5 5 5M16 7l5 5-5 5M13.5 5l-3 14"/>', 'کد', 'Code'],
  palette:[3, '<path d="M12 3a9 9 0 1 0 0 18c1.6 0 2-1 1.6-2.2-.5-1.4.3-2.8 2-2.8H18a3 3 0 0 0 3-3c0-5.5-4-10-9-10zM7.5 11v.01M10.5 7.5v.01M15 8v.01"/>', 'پالت رنگ', 'Palette'],
  phone:[4, '<rect x="7" y="3" width="10" height="18" rx="2"/><path d="M11 17.5h2"/>', 'موبایل', 'Phone'],
  database:[5, '<ellipse cx="12" cy="6" rx="8" ry="3"/><path d="M4 6v12c0 1.7 3.6 3 8 3s8-1.3 8-3V6M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3"/>', 'پایگاه داده', 'Database'],
  server:[4, '<rect x="3" y="4" width="18" height="7" rx="2"/><rect x="3" y="13" width="18" height="7" rx="2"/><path d="M7 7.5v.01M7 16.5v.01"/>', 'سرور', 'Server'],
  flask:[2, '<path d="M9 3h6M10 3v6l-5.5 9.5A1.7 1.7 0 0 0 6 21h12a1.7 1.7 0 0 0 1.5-2.5L14 9V3M7.5 15h9"/>', 'آزمایش', 'Flask'],
  rocket:[3, '<path d="M12 3c3.5 2 5 5.5 5 9.5L15 16H9l-2-3.5C7 8.5 8.5 5 12 3zM12 9.5v.01M7 13l-3 4 4-.5M17 13l3 4-4-.5M12 19v2"/>', 'موشک', 'Rocket'],
  robot:[0, '<rect x="5" y="8" width="14" height="11" rx="2"/><path d="M12 4v4M9.5 13v.01M14.5 13v.01M2.5 12v4M21.5 12v4"/>', 'ربات', 'Robot'],
  book:[1, '<path d="M12 6C9.5 4.3 6.5 4 3 4.5v14c3.5-.5 6.5-.2 9 1.5 2.5-1.7 5.5-2 9-1.5v-14c-3.5-.5-6.5-.2-9 1.5zM12 6v14"/>', 'کتاب', 'Book'],
  shield:[5, '<path d="M12 3l8 3v6c0 4.5-3.3 7.6-8 9-4.7-1.4-8-4.5-8-9V6zM9 12l2 2 4-4"/>', 'سپر', 'Shield'],
  chart:[4, '<path d="M4 20h16M7 16v-4M12 16V6M17 16V9"/>', 'نمودار', 'Chart'],
  chat:[5, '<path d="M4 5h16v11H11l-5 4v-4H4z"/>', 'گفتگو', 'Chat'],
  cloud:[0, '<path d="M7 18a4 4 0 0 1-.5-8A6 6 0 0 1 18 9.5a4.3 4.3 0 0 1-.5 8.5z"/>', 'ابر', 'Cloud'],
  bolt:[1, '<path d="M13 3L5 14h6l-1 7 8-11h-6z"/>', 'صاعقه', 'Bolt'],
  cart:[3, '<path d="M3 4h2.5l2.5 11h10l2-8H6.3M9 19.5v.01M17 19.5v.01"/>', 'سبد خرید', 'Cart'],
  star:[2, '<path d="M12 4l2.5 5 5.5.8-4 3.9.9 5.5L12 16.6 7.1 19.2 8 13.7 4 9.8 9.5 9z"/>', 'ستاره', 'Star'],
};
export const markName = k => T(MARKS[k][2], MARKS[k][3]);
const hue = id => [...String(id)].reduce((n, c) => (n * 31 + c.charCodeAt(0)) % 997, 7) % 6;

// mark draws x, which has an ID, a Name and maybe an Avatar. state is a small dot on its corner: live or err.
export function mark(x, size = '', state = ''){
  const a = x?.Avatar || '', k = a.replace(/^mark:/, ''), m = Object.hasOwn(MARKS, k) && MARKS[k], photo = a.startsWith('data:image/');
  return `<span class="mk ${size} h${m ? m[0] : hue(x?.ID)}" aria-hidden="true">${photo ? `<img src="${esc(a)}" alt="">` : m ? `<svg viewBox="0 0 24 24">${m[1]}</svg>` : esc([...(x?.Name || '?')][0].toUpperCase())}${state ? `<i class="${state}"></i>` : ''}</span>`;
}
