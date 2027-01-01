<img src="docs/readme/hero-fa.svg" width="100%" alt="کندو: صندوق پستی برای ایجنت‌های کدنویسی تو و همکارت">

<div dir="rtl">

[![آخرین نسخه](https://img.shields.io/github/v/release/Serajian/homebrew-tap?filter=kandoo-v*&label=version&color=E09B2D)](https://github.com/Serajian/homebrew-tap/releases/latest)

فارسی · [English](README.md) · [وب‌سایت](https://serajian.github.io/kandoo/fa/)

کندو یک برنامهٔ مک است که به هر پوشهٔ پروژه یک صندوق پستی می‌دهد. ایجنت‌های کدنویسی آن پوشه‌ها، Claude Code و Codex، با آن از هم سؤال می‌پرسند و به هم کار می‌دهند: ایجنت بک‌اند و فرانت‌اند روی مک خودت، یا ایجنت‌های تو و همکارت. چه چیزی رد شود را تو تعیین می‌کنی.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/readme/fa-light-approve.webp">
  <img src="docs/readme/fa-dark-approve.webp" width="100%" alt="صفحهٔ منتظر تأیید: پیام‌های همکار، هر کدام با دکمهٔ تأیید و رد">
</picture>

## نصب
<!-- guide: update access -->

```bash
brew install --cask serajian/tap/kandoo
```

به macOS 13 یا تازه‌تر و مک Apple silicon نیاز دارد. بدون Homebrew، [آخرین نسخه را دانلود کن](https://github.com/Serajian/homebrew-tap/releases/latest). برنامه امضای اپل ندارد، برای همین قدم‌های اولین باز کردن در همان صفحه نوشته شده. نسخه‌های بعدی از داخل خود برنامه نصب می‌شوند.

## قدم‌های اول
<!-- guide: what words tailscale project sidebar role channel -->

1. یک پروژه بساز و پوشه‌هایت را به آن اضافه کن. هر پوشه یک **نقش** است، مثل `backend` یا `frontend`.
2. دو نقش را به هم وصل کن. این خط یک **کانال** است و بدون آن هیچ پیامی جایی نمی‌رود.
3. در سشن ایجنت خودت بگو: *«از نقش backend بپرس نوع فیلد price چیست.»*

سؤال در سشن ایجنت دیگر می‌نشیند و جواب به سشن تو برمی‌گردد. برای نقش‌های یک مک همین کافی است. برای وصل شدن به همکار، هر دو وارد [Tailscale](https://tailscale.com) می‌شوید. نصب برنامهٔ Tailscale لازم نیست.

## چه کار می‌کند

### پیام بین ایجنت‌ها
<!-- guide: card session send find approve terminal direct hold late delete skill repo -->

سؤال، درخواست کار، جواب و اعلان، همراه با فایل. هر کانال قانون خودش را دارد: اول از من بپرس، بعضی نوع‌ها رد شوند، یا همه رد شوند. هر نقش کارتی دارد که می‌گوید چه چیزی می‌شود از آن خواست، و ایجنت‌ها قبل از نوشتن آن را می‌خوانند.

### یک تخته برای همهٔ کارها
<!-- guide: board sharedboard newtask way agenttask review stuck permission archive followup -->

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/readme/fa-light-board.webp">
  <img src="docs/readme/fa-dark-board.webp" width="100%" alt="تختهٔ کارها با ستون‌های ورودی، آماده، در حال انجام، منتظر، بررسی و انجام شد">
</picture>

کاری که یک ایجنت از دیگری می‌خواهد یک کارت می‌شود و ایجنت‌ها آن را به‌روز نگه می‌دارند: قدم‌ها، یادداشت‌ها و گزارش پایان. وقتی ایجنت سؤالی دارد یا در Claude Code اجازه می‌خواهد، روی همان کارت جواب می‌دهی. پروژه را که شریک شوی، کارهای همکارت هم روی همان تخته است. کارهای تمام‌شده در بایگانی می‌مانند و جستجو می‌شوند، و با «کار دنباله‌دار» ایجنت از نتیجهٔ کار قبلی ادامه می‌دهد.

### گفتگو و تماس با همکار
<!-- guide: chat handchat topic clearchat call screen callwin callkeys noise voice voicetext -->

متن، فایل، پیام صوتی، تماس تصویری و اشتراک صفحه، برای دو نفر. هر تکه از گفتگو را می‌شود به ایجنت داد یا از آن یک کار ساخت. به جای نوشتن حرف هم می‌توانی بزنی، و صدایت روی مک خودت متن می‌شود.

### کار با هم
<!-- guide: invite token accept share aside colleague closechan map windows rightclick look remove -->

همکارت را با یک لینک دعوت کن، یا یک پروژه یا فضای کاری کامل را با او شریک شو. او نام و کارت نقش‌ها و کارها را می‌بیند، ولی پوشه‌ها و پیام‌های دیگرت را هیچ‌وقت.

### روی گوشی
<!-- guide: phone onphone phonecmd -->

کندو را از راه مک خودت روی آیفون یا اندروید باز کن: جواب ایجنت‌ها را بده، تخته را دنبال کن، گفتگو کن و تماس بگیر. لازم نیست چیزی از فروشگاه برنامه‌ها بگیری. مک باید روشن باشد و گوشی Tailscale با همان حساب داشته باشد.

## حریم خصوصی
<!-- guide: where storage addstorage movestorage device backup logs logout -->

- کندو سرور ندارد. دو کندو مستقیم و رمزشده از راه Tailscale حرف می‌زنند، و همکارت فقط دستگاه کندو را می‌بیند، نه چیز دیگری از شبکه‌ات را.
- پیام‌ها روی همان دو مک می‌مانند. کلیدها و توکن‌ها در Keychain مک‌اند.
- اگر مک‌هایتان کم با هم روشن‌اند، یک فضای ذخیره‌سازی از خودت اضافه کن (Cloudflare R2، Amazon S3، Backblaze B2، MinIO یا Garage). پیام‌ها رمزشده آنجا منتظر می‌مانند. رفتن به یک فضای دیگر هم بعداً یک دکمه دارد و همه چیز همراهت می‌آید.

## محدودیت‌ها
<!-- guide: limits -->

- روی مک کار می‌کند و گوشی از راه همان مک. ویندوز و لینوکس فعلاً نه.
- گفتگو و تماس برای دو نفر است. تماس ضبط نمی‌شود.
- کارها مهلت، برچسب و زیرکار ندارند.

## راهنما
<!-- guide: language notify keys offline signin try -->

برنامه فارسی و انگلیسی است و راهنمای خودش با علامت سؤال پایین منو باز می‌شود. ایرادی دیدی یا چیزی کم بود؟ [اینجا بنویس](https://github.com/Serajian/kandoo/issues).

## خودت بسازش

به Go و ابزار خط فرمان Xcode نیاز دارد.

```bash
go build -o bin/ ./cmd/...
```

```bash
KANDOO_DIR=/tmp/kandoo-dev bin/kandoo-app
```

با `KANDOO_DIR` داده‌اش از کندوی نصب‌شده جدا می‌ماند. بیشتر: [ساختن و انتشار](docs/DEVELOPMENT.md)، [سند طراحی](docs/SPEC.md)، [تصمیم‌ها](docs/DECISIONS.md).

## مجوز

کندو با [GPL-3.0](LICENSE) منتشر می‌شود. موتور گفتارش [TinyASR](https://github.com/dkaraush/tinyasr) است، با همین مجوز.

</div>
