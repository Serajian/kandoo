// What went wrong, in words. The window and the phone say the same.
import {T} from './data.js';
import {L} from './texts.js';

const SAYS = {
  elsewhere:['این مال دستگاه دیگری از توست', 'This belongs to another device of yours'], closed:['این کانال بسته شده', 'This channel is closed'],
  blocked:['این شخص مسدود است', 'This person is blocked'], too_big:['فایل از سقف این کانال بزرگ‌تر است', 'A file is larger than this channel allows'],
  too_late:['این پیام دیگر در این مرحله نیست', 'This message has moved on already'], reminders:['سقف یادآوری این پیام پر شده', 'No more reminders are allowed for this message'],
  password:['رمز درست نیست، یا کمتر از ۸ حرف است', 'The password is wrong, or shorter than 8 characters'], offline:['کندو به Tailscale وصل نیست', 'Kandoo is not connected to Tailscale'],
  invite:['این لینک کار نمی‌کند: یا کامل نیست، یا وقتش تمام شده، یا قبلاً استفاده شده. یکی تازه بگیر', 'This link does not work: it is cut off, too old or used already. Ask for a new one'],
  signed_out:['به Claude وارد نشده‌ای', 'You are not signed in to Claude'],
  in_call:['الان در تماس هستی', 'You are in a call'],
  device_off:['آن دستگاه روشن نیست. این کار را وقتی روشن بود انجام بده', 'That device is off. Do this once it is on'], need_token:['برای این کار توکن Tailscale لازم است', 'This needs a Tailscale token'],
  download:L.updBroke, still_shared:['Tailscale هنوز دسترسی را نگه داشته. از صفحهٔ دستگاه‌ها برش دار', 'Tailscale still keeps the access. Take it away on the machines page'],
  ts_token:['Tailscale این توکن را قبول نکرد', 'Tailscale did not accept the token'], no_answer:['از آن طرف جوابی نیامد. ببین کندوی آن طرف باز است و دوباره بزن', 'No answer from the other side. Check that Kandoo is open there and try again'],
  token:['سرویس این توکن را قبول نکرد', 'The service did not accept the token'], access:['این توکن به این ریپو راه ندارد', 'This token cannot reach the repository'],
  not_allowed:['این کار اجازه ندارد', 'This is not allowed'], exists:['چنین چیزی از قبل هست', 'This is there already'], not_found:['پیدا نشد', 'Not found'],
  invalid:['چیزی خالی مانده یا درست نیست', 'Something is empty or not right'],
};
export const sentence = r => SAYS[r.Code] ? T(...SAYS[r.Code]) : T('نشد: ', 'Did not work: ') + r.Error;
