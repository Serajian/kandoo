## نصب روی مک

به macOS 13 یا تازه‌تر نیاز دارد و روی هر دو نوع مک (Apple و Intel) کار می‌کند.

با Homebrew یک دستور کافی است و هشداری هم نمی‌آید:

```bash
brew install --cask serajian/tap/kandoo
```

بدون Homebrew:

۱. بستهٔ مک خودت را دانلود و باز کن (`Kandoo-Apple.dmg` برای مک‌های M1 به بعد، `Kandoo-Intel.dmg` برای مک‌های Intel؛ About This Mac در منوی اپل می‌گوید کدام است)، و Kandoo را روی پوشهٔ Applications بکش.

۲. کندو را از Applications باز کن. مک می‌گوید نمی‌تواند سازنده را تأیید کند. **Done** را بزن، نه Move to Trash.

۳. به System Settings، بخش Privacy & Security برو، پایین صفحه کنار نام Kandoo دکمهٔ **Open Anyway** را بزن و با رمز مک تأیید کن.

این کار فقط یک بار لازم است. نسخه‌های بعدی را کندو خودش می‌گیرد، امضایشان را بررسی می‌کند و نصب می‌کند.

---

## Install on a Mac

Needs macOS 13 or newer, on Apple silicon or Intel.

With Homebrew one command does it, and no warning comes up:

```bash
brew install --cask serajian/tap/kandoo
```

Without Homebrew:

1. Download the package for your Mac (`Kandoo-Apple.dmg` for M1 and later, `Kandoo-Intel.dmg` for Intel; About This Mac in the Apple menu tells which), open it, and drag Kandoo onto Applications.
2. Open Kandoo from Applications. macOS says it cannot verify the developer. Choose **Done**, not Move to Trash.
3. Go to System Settings, Privacy & Security, scroll down to Kandoo and choose **Open Anyway**.

This is needed once. Kandoo fetches newer versions by itself and checks their signature.
