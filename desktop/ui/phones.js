// The tab of the settings that lets the user's own phones in, see app/phone.go.
import {D, T, esc, fa, when} from './data.js';
import {btn, tog} from './views.js';
import {qr} from './dialogs.js';

const hint = text => `<p class="hint" style="margin-top:12px">${text}</p>`;
function door(){
  const {Door, NoHTTPS, Trouble} = D.Phone;
  if(!D.Net.Running) return `<p class="hint" style="margin-top:12px">${T('گوشی از راه Tailscale به این مک می‌رسد و الان وصل نیست.', 'The phone reaches this Mac over Tailscale, which is not connected now.')}</p><div class="row2" style="margin-top:10px">${btn(T('تنظیمات Tailscale', 'Tailscale settings'), 'prefs|conn|ts')}</div>`;
  if(NoHTTPS) return hint(T('یک بار باید HTTPS را در Tailscale روشن کنی: در صفحه‌ای که باز می‌شود، پایین صفحه، Enable HTTPS را بزن.', 'You have to switch on HTTPS in Tailscale once: on the page that opens, at the bottom, press Enable HTTPS.')) + `<div class="row2" style="margin-top:10px">${btn(T('باز کردن صفحه', 'Open the page'), 'openurl|https://login.tailscale.com/admin/dns', 'pri')}</div>`;
  if(Trouble) return `<p class="errbox" style="margin-top:12px">${T('راه گوشی باز نشد. کندو خودش دوباره امتحان می‌کند. ', 'The way for the phone did not open. Kandoo tries again by itself. ')}<bdi>${esc(Trouble)}</bdi></p>`;
  if(!Door.Link) return `<p class="wait" style="margin-top:14px">${T('در حال باز کردن راه گوشی. بار اول تا یک دقیقه طول می‌کشد.', 'Opening the way for the phone. The first time takes up to a minute.')}</p>`;
  return qr(Door) + `<p class="hint" style="margin-top:12px;max-width:none;text-align:center">${T('Tailscale گوشی، با همین حساب، روشن باشد. دوربین گوشی را روی این بگیر.', 'Tailscale has to be on on the phone, with the same account. Point its camera at this.')}</p>
    <p class="hint" style="margin-top:4px;max-width:none;text-align:center"><bdi>${esc(Door.Link.split('#')[0])}</bdi></p>`;
}

export function phonePart(){
  const {Asks, Phones} = D.Phone, on = D.Settings.phone === '1';
  return `<div class="rows" style="margin-top:12px">${tog(T('کندو روی گوشی', 'Kandoo on the phone'), on, 'setting|phone|' + (on ? 0 : 1),
      T('آیفون و اندروید، از راه همین مک. فقط دستگاه‌های حساب Tailscale خودت می‌رسند و هر گوشی یک بار اینجا اجازه می‌گیرد. نام این مک در فهرست عمومی گواهی‌های HTTPS دیده می‌شود.', 'iPhone and Android, through this Mac. Only devices of your own Tailscale account can reach it, and each phone has to be allowed here once. The name of this Mac shows in the public list of HTTPS certificates.'))}
      ${(on && Asks || []).map(a => `<div class="lrow" data-key="ask ${a.ID}"><span class="bell"></span><span class="l"><b><bdi>${esc(a.Name)}</bdi> ${T('می‌خواهد وصل شود', 'wants to connect')}</b><span class="path" style="direction:inherit">${T('اگر همین عدد روی گوشی خودت هست، اجازه بده.', 'Allow it if your own phone shows the same number.')}</span></span>
        <span class="bignum">${fa(a.Number)}</span><span class="row2">${btn(T('اجازه بده', 'Allow'), `phoneanswer|${a.ID}|1`, 'pri')}${btn(T('نه', 'No'), `phoneanswer|${a.ID}|`)}</span></div>`).join('')}</div>
    ${on ? door() : ''}
    ${Phones?.length ? `<div class="sect">${T('گوشی‌های وصل', 'Connected phones')}</div><div class="rows">${Phones.map(p => `<div class="lrow" data-key="phone ${p.ID}"><span class="pdot ${p.Open ? 'live' : ''}"></span><span class="l"><b><bdi>${esc(p.Name)}</bdi></b><span class="path" style="direction:inherit">${p.Open ? T('کندو رویش باز است', 'Kandoo is open on it') : T('از ', 'Since ') + when(p.At)}</span></span>${btn(T('قطع کن', 'Disconnect'), 'phoneremove|' + p.ID, 'quiet')}</div>`).join('')}</div>` : ''}`;
}
