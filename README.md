<p align="center"><img src="assets/icon.png" width="128" alt="Smile Booster logo"></p>

<h1 align="center">Smile Booster</h1>

<p align="center">
A free game booster for Windows 10 and 11, made by Hussain (Smile4Gaming).<br>
برنامج مجاني لتسريع الألعاب على ويندوز 10 و 11، من صنع حسين (Smile4Gaming).
</p>

<p align="center">
<a href="https://github.com/Smile4Gaming/SmileBooster/releases/latest/download/SmileBoosterSetup.exe"><b>⬇ Download SmileBoosterSetup.exe · تحميل البرنامج</b></a>
<br><br>
<a href="#english">English</a> · <a href="#العربية">العربية</a> · <a href="#build-from-source">Build from source</a>
</p>

---

## English

### What it does

- **Game mode**: pauses the background apps you pick while you play, and brings them back when you stop. Discord and OBS are never touched.
- **Temperatures and FPS**: CPU and GPU temperature, load and FPS, with a neon overlay on top of your game.
- **Recording without OBS**: records with your graphics card, with each sound on its own track (game, mic, Discord), a live level and volume (up to 200%) for each, your webcam in the corner you choose, and H.265, H.264 or AV1. You choose the shortcut, and there are ready-made Stream Deck buttons.
- **Instant replay**: keeps the last minutes of play and saves them when you say your word, press a shortcut or a Stream Deck key. The word is recognised on your PC, without the internet.
- **Library and studio**: all your clips in one place, a quick trim that keeps the quality, and a studio in its own window: video and audio tracks, cuts, speed, 50 transitions, 50 text looks, 100 fonts, stickers and flags, a mixer with sound filters, captions in the Gulf dialect, cutting to the beat, automatic shorts, 100 channel intros and outros, a thumbnail maker, and saving as MP4, MOV, MKV, WebM, AVI, GIF or sound only with your own saved settings.
- **My games**: every game on your PC on one page.
- **Your colours**: ten interface colours or your own, for the app and the studio.
- **Screen colors**: brightness, contrast, gamma and digital vibrance like the NVIDIA Control Panel, saved as profiles you switch from the app, the tray or a Stream Deck. It can also bring in the profiles you already have in Windows Color Management.
- **Cleaning and RAM**: temporary files, old Windows updates and caches, and freeing standby memory like ISLC.
- **Network**: ping, jitter and DNS check, one-click fixes you can undo, a speed test, and a line watch that shows whether drops come from your home network or your internet provider.
- **Before you stream**: a pre-stream check, an alert for new NVIDIA drivers, scheduled maintenance with a report, Windows file repair (DISM and SFC), drive life, RAM speed (XMP/EXPO) and temperatures at rest and under load.
- **PC optimizer and protection scan**: suggests startup apps and services to turn off (with undo), and runs a security check with a report. Warnings you know can be ignored so they don't come back. Any file can be checked with Windows Defender, its signature and its VirusTotal fingerprint.
- **App updates**: updates your programs quietly through winget.
- **Updates itself**: tells you when a new version is out and installs it with one click.
- **Two languages**: English and Arabic.

### Requirements

| | |
|---|---|
| **Windows** | Windows 10 (version 2004 or newer) or Windows 11, 64-bit |
| **Permission** | Administrator, asked once during install |
| **WebView2** | Microsoft Edge WebView2 Runtime. Windows 11 and updated Windows 10 already have it; if it is missing, the app opens Microsoft's download page |
| **Disk space** | About 200 MB for the app, plus space for your recordings |
| **Graphics card** | Recording works with NVIDIA, AMD and Intel. Digital vibrance works with NVIDIA only |
| **Internet** | Only for the network test, the speed test and app updates |

### How to install

1. Download **SmileBoosterSetup.exe** from the [latest release](https://github.com/Smile4Gaming/SmileBooster/releases/latest).
2. Open the file. If Windows shows **"Windows protected your PC"**, click **More info**, then **Run anyway**. This message appears because the app is not signed with a paid certificate.
3. Click **Yes** when Windows asks for administrator permission.
4. Pick your options: the install folder, a desktop shortcut, starting with Windows, and the **PawnIO** driver for CPU temperature (recommended).
5. Click **Install**, then **Finish**.

- **Language**: press the language button under the logo. The app remembers your choice.
- **Update**: the app tells you when a new version is out. Press **Update now** on the home page. Or download the newer **SmileBoosterSetup.exe** and run it. Your settings stay as they are.
- **Uninstall**: **Settings** → **Apps** → **Installed apps** → **Smile Booster** → **Uninstall**.

### Good to know

- To see the overlay on top of a game, set the game's display mode to **Borderless** or **Windowed Fullscreen**.
- Some antivirus programs may warn about a new, unsigned app that pauses programs and installs a temperature driver. The full source code is here for anyone to check.
- Smile Booster does not inject into games and does not read or change game memory or game files. It records the screen the same way OBS does.
- No account, no ads and no data collection. The network page contacts Cloudflare (speed test) and ipinfo.io (to show your internet provider). The app checks GitHub twice a day for a new version (you can turn this off on the Update page) and NVIDIA's site once a day for a new driver. Captions download Whisper from GitHub and its model from Hugging Face the first time you use them.
- Settings, logs and tools are kept in `%APPDATA%\SmileBooster`.

---

<div dir="rtl">

## العربية

### شنو يسوي البرنامج

- **وضع اللعب**: يوقف البرامج اللي تختارها بالخلفية وقت اللعب، ويرجّعها لما تخلص. الدسكورد وOBS ما ينلمسون أبداً.
- **الحرارة والفريمات**: حرارة المعالج وكرت الشاشة والضغط عليهم والفريمات، مع نافذة عائمة بأرقام نيون فوق اللعبة.
- **التصوير بدون OBS**: يصوّر بكرت الشاشة، وكل صوت بتراك منفصل (اللعبة، المايك، الدسكورد) مع مستوى صوت كل تراك وتقدر ترفعه لين 200%، وكاميرتك بالزاوية اللي تختارها، وبصيغة H.265 أو H.264 أو AV1. الاختصار تختاره بنفسك، وفيه أزرار جاهزة للستريم دك.
- **الإعادة الفورية**: يحتفظ بآخر دقائق من اللعب ويحفظها لما تقول كلمتك، أو تضغط اختصار، أو زر بالستريم دك. والكلمة يعرفها البرنامج على جهازك بدون إنترنت.
- **المكتبة والاستوديو**: كل مقاطعك بمكان واحد، وقص سريع بدون ما تنقص الجودة، واستوديو بنافذة لحاله: تراكات فيديو وصوت، وقص وسرعة، و50 انتقال، و50 شكل للنصوص، و100 خط، وملصقات وأعلام، ومكسر بفلاتر صوت، وترجمة كلام باللهجة الخليجية، وقص على دقة الموسيقى، وشورتس تلقائية، و100 مقدمة وخاتمة للقناة، وصانع صور مصغرة، والحفظ بصيغ MP4 و MOV و MKV و WebM و AVI و GIF أو الصوت بس، بإعدادات خاصة تحفظها.
- **ألعابي**: كل ألعاب جهازك بصفحة وحدة.
- **ألوانك**: عشرة ألوان للواجهة أو لون من عندك، للبرنامج والاستوديو.
- **ألوان الشاشة**: السطوع والتباين والجاما والتشبع الرقمي مثل لوحة تحكم NVIDIA، تحفظها بروفايلات وتتنقل بينها من البرنامج أو جنب الساعة أو من الستريم دك. ويقدر يسحب البروفايلات الموجودة عندك في إدارة الألوان بالويندوز.
- **التنظيف والرام**: الملفات المؤقتة وتحديثات الويندوز القديمة والكاش، وتفضية الرام مثل برنامج ISLC.
- **الشبكة**: فحص البنج والتذبذب والـ DNS، وإصلاحات بضغطة تقدر ترجع عنها، واختبار سرعة، ومراقبة الخط تقول لك إذا التقطيع من شبكة البيت ولا من شركة الإنترنت.
- **قبل الستريم**: فحص قبل البث، وتنبيه لما ينزل تعريف NVIDIA جديد، وصيانة تلقائية بتقرير، وإصلاح ملفات ويندوز (DISM و SFC)، وعمر الهارديسكات وسرعة الرام (XMP/EXPO) والحرارة وهو مرتاح ووقت الضغط.
- **تحسين الجهاز والحماية**: يقترح برامج وخدمات توقفها من التشغيل مع الويندوز (مع رجوع)، وفحص أمان بتقرير. والتنبيهات اللي تعرفها تقدر تتجاهلها عشان ما ترجع تطلع. وتقدر تفحص أي ملف بـ Windows Defender مع توقيعه وبصمته لـ VirusTotal.
- **تحديث البرامج**: يحدّث برامجك بهدوء عن طريق winget.
- **يحدّث نفسه**: يعلمك لما تنزل نسخة جديدة، ويثبّتها بضغطة وحدة.
- **لغتين**: العربي والإنجليزي.

### المتطلبات

| | |
|---|---|
| **الويندوز** | ويندوز 10 (إصدار 2004 أو أحدث) أو ويندوز 11، نسخة 64 بت |
| **الصلاحية** | صلاحية المسؤول، يطلبها مرة وحدة وقت التثبيت |
| **WebView2** | موجود أصلاً في ويندوز 11 وويندوز 10 المحدّث. لو ناقص، البرنامج يفتح لك صفحة التحميل من مايكروسوفت |
| **المساحة** | تقريباً 200 ميقا للبرنامج، وزيادة لمقاطع التصوير |
| **كرت الشاشة** | التصوير يشتغل مع NVIDIA و AMD و Intel. التشبع الرقمي لكروت NVIDIA بس |
| **الإنترنت** | بس لفحص الشبكة واختبار السرعة وتحديث البرامج |

### طريقة التثبيت

1. نزّل ملف **SmileBoosterSetup.exe** من [آخر إصدار](https://github.com/Smile4Gaming/SmileBooster/releases/latest).
2. افتح الملف. لو طلعت لك رسالة **Windows protected your PC**، اضغط **More info** بعدين **Run anyway**. هالرسالة تطلع لأن البرنامج مب موقّع بشهادة مدفوعة.
3. اضغط **Yes** لما الويندوز يطلب صلاحية المسؤول.
4. اختار الخيارات: مكان التثبيت، اختصار على سطح المكتب، التشغيل مع الويندوز، وتعريف **PawnIO** لقراءة حرارة المعالج (موصى به).
5. اضغط **Install** (أو «تثبيت»)، بعدين **Finish** (أو «إنهاء»).

- **اللغة**: اضغط زر اللغة تحت الشعار، والبرنامج يحفظ اختيارك.
- **التحديث**: البرنامج يعلمك لما تنزل نسخة جديدة، واضغط **حدّث الحين** في الصفحة الرئيسية. أو نزّل ملف **SmileBoosterSetup.exe** الأحدث وشغّله. وإعداداتك تبقى مثل ما هي.
- **إزالة البرنامج**: **Settings** ← **Apps** ← **Installed apps** ← **Smile Booster** ← **Uninstall**.

### معلومات تهمك

- عشان النافذة العائمة تطلع فوق اللعبة، خل وضع العرض في اللعبة **Borderless** أو **Windowed Fullscreen**.
- بعض برامج الحماية ممكن تحذّر من البرنامج لأنه جديد ومب موقّع، ولأنه يوقف برامج ويثبّت تعريف الحرارة. الكود كامل موجود هني وأي أحد يقدر يشيّك عليه.
- البرنامج ما يدخل داخل الألعاب، وما يقرا ولا يغيّر ذاكرة اللعبة أو ملفاتها. ويصوّر الشاشة بنفس طريقة OBS.
- ما فيه حساب ولا إعلانات ولا جمع بيانات. صفحة الشبكة بس تتصل بـ Cloudflare (اختبار السرعة) و ipinfo.io (عشان تعرض اسم شركة الإنترنت). والبرنامج يشيّك على GitHub مرتين باليوم إذا فيه نسخة جديدة (تقدر تطفيها من صفحة «تحديث»)، وعلى موقع NVIDIA مرة باليوم إذا فيه تعريف جديد. والترجمة تنزّل أداة Whisper من GitHub ونموذجها من Hugging Face أول مرة تستخدمها.
- الإعدادات والسجل والأدوات محفوظة في `%APPDATA%\SmileBooster`.

</div>

---

## Made by · من صنع

**Hussain (Smile4Gaming)** ·
[Twitch](https://www.twitch.tv/smile4gaming10) ·
[YouTube](https://www.youtube.com/user/Smile4Gaming) ·
[TikTok](https://www.tiktok.com/@smile4gmaing10) ·
[Instagram](https://www.instagram.com/hussain_albalushi_93/) ·
[Linktree](https://linktr.ee/smile4gaming)

---

## Build from source

For developers. Needs **Go 1.27 or newer** and no internet: every library is in `third_party/`, and the bundled programs are in `payload/` (the FFmpeg recording engine is kept compressed as `payload/ffmpeg.exe.gz` so it fits in Git).

1. Download the code: **Code** → **Download ZIP**, or `git clone https://github.com/Smile4Gaming/SmileBooster.git`.
2. Build:
   - Windows (PowerShell):
     ```
     powershell -ExecutionPolicy Bypass -File build.ps1
     ```
   - Linux / macOS / Git Bash:
     ```
     ./build.sh
     ```
Output: `dist/SmileBoosterSetup.exe` (the installer) and `dist/SmileBooster.exe`.

Tests: `go test ./...` (with `GOFLAGS=-mod=mod GOPROXY=off`).

Stream Deck and shortcuts: `SmileBooster.exe --color "Profile name"`, `--color normal`, `--color next`, `--rec toggle`, `--rec marker`, `--rec replay` (save the instant replay). The studio opens with `--studio "clip.mp4"` (add `--trim` for the quick trim).

```
cmd/smilebooster  the program
cmd/setup         the installer (program, PawnIO, FFmpeg, logo)
internal/booster  game mode, game detection, pause/resume, cleaning
internal/sensors  temperatures (PawnIO, NVML, D3DKMT) and load
internal/recorder recording (ddagrab + hardware encoders, WASAPI audio tracks), instant replay, webcam, mouse trail
internal/studio   the clip studio: project, FFmpeg export (zoom, transitions, overlays, captions, 9:16), local media server, Whisper
internal/voice    the offline word spotter for instant replay (MFCC + DTW)
internal/maint    scheduled maintenance
internal/nvdriver NVIDIA driver check
internal/pctools  network check and fixes, speed test, PC optimizer, protection scan
internal/display  screen colours: gamma ramps, NVIDIA vibrance, ICC profiles (Color Management)
internal/hotkey   recording shortcuts
internal/i18n     English/Arabic switch; en.json holds every English text
internal/winsys   RAM, power plans, scheduled tasks, shortcuts, global hotkeys
internal/fps      FPS through ETW
internal/sysinfo  PC specs (WMI/CIM through PowerShell)
internal/updater  app updates through winget
internal/selfupdate  Smile Booster's own updates from GitHub releases (checked with SHA-256)
internal/ui       the window (WebView2), overlay, tray icon
assets            icon and manifests
```

## License

Smile Booster's own code is under the [MIT License](LICENSE).

## Code signing policy

How releases are built and signed, who approves them, and what the app connects to: [CODE_SIGNING.md](CODE_SIGNING.md).

## Third-party software

Smile Booster includes FFmpeg (LGPL v3), the PawnIO driver installer (GPL v2), go-webview2 (MIT) and the Tektur font (SIL Open Font License). Details and full license texts: [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt).
