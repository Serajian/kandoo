## نصب روی مک

به macOS 13 یا تازه‌تر نیاز دارد و فقط روی مک‌های Apple silicon (M1 به بعد) کار می‌کند. آخرین نسخه برای مک‌های Intel، [1.0.7](https://github.com/Serajian/homebrew-tap/releases/tag/kandoo-v1.0.7) است.

با Homebrew یک دستور کافی است و هشداری هم نمی‌آید:

```bash
brew install --cask serajian/tap/kandoo
```

بدون Homebrew:

۱. `Kandoo-Apple.dmg` را دانلود و باز کن و Kandoo را روی پوشهٔ Applications بکش.

۲. کندو را از Applications باز کن. مک می‌گوید نمی‌تواند سازنده را تأیید کند. **Done** را بزن، نه Move to Trash.

۳. به System Settings، بخش Privacy & Security برو، پایین صفحه کنار نام Kandoo دکمهٔ **Open Anyway** را بزن و با رمز مک تأیید کن.

این کار فقط یک بار لازم است. نسخه‌های بعدی را کندو خودش می‌گیرد، امضایشان را بررسی می‌کند و نصب می‌کند.

---

## Install on a Mac

Needs macOS 13 or newer and a Mac with Apple silicon (M1 or later). The last version for Intel is [1.0.7](https://github.com/Serajian/homebrew-tap/releases/tag/kandoo-v1.0.7).

With Homebrew one command does it, and no warning comes up:

```bash
brew install --cask serajian/tap/kandoo
```

Without Homebrew:

1. Download `Kandoo-Apple.dmg`, open it, and drag Kandoo onto Applications.
2. Open Kandoo from Applications. macOS says it cannot verify the developer. Choose **Done**, not Move to Trash.
3. Go to System Settings, Privacy & Security, scroll down to Kandoo and choose **Open Anyway**.

This is needed once. Kandoo fetches newer versions by itself and checks their signature.
