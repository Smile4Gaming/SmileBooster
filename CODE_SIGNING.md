# Code signing policy

Windows releases of Smile Booster are built from this repository by GitHub
Actions ([build workflow](.github/workflows/build.yml)), on GitHub-hosted
runners only. The installer attached to each
[release](https://github.com/Smile4Gaming/SmileBooster/releases) is
`SmileBoosterSetup.exe`, and every release lists its SHA-256 so it can be checked.

**Status:** releases are not signed yet. Until they are, check the SHA-256
listed on each release against the file you downloaded. If free code signing
(for example from the [SignPath Foundation](https://signpath.org/)) is approved
later, this page will say who signs the installers.

## What is signed

Only `SmileBoosterSetup.exe`, built by the workflow above from the tagged
commit of this repository. Third-party programs inside the installer (FFmpeg
and the PawnIO installer) are the unchanged files published by their own
projects; see [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt).

## Team roles

| Role | Members |
|---|---|
| Committers and reviewers | [Hussain (Smile4Gaming)](https://github.com/Smile4Gaming) |
| Approvers | [Hussain (Smile4Gaming)](https://github.com/Smile4Gaming) |

Every signing request is approved by hand. All members use multi-factor
authentication for GitHub and SignPath.

## Privacy policy

Smile Booster has no account, no ads and no analytics, and it does not collect
or send personal data. It connects to other systems only for the features
below:

| Connection | When | Can it be turned off |
|---|---|---|
| GitHub (`api.github.com`) | Checks for a new Smile Booster version twice a day | Yes, on the Update page |
| NVIDIA or Intel (`nvidia.com`, `intel.com`) | Checks for a new driver for your graphics card once a day | Yes, on the Update page |
| Cloudflare speed test | Only when you start the speed test | Runs only when you ask |
| ipinfo.io | During the network check, to show your internet provider's name | Runs only when you start the check, or in scheduled maintenance if you chose the network check |
| Ping and DNS tests (your router, public DNS servers, game servers) | During the network check and the line watch | Runs only when you start them, or in scheduled maintenance if you chose the network check |
| winget (Microsoft) | When you check for app updates | Runs only when you ask, or in scheduled maintenance if you chose app updates |
| GitHub and Hugging Face | The first time you use captions, to download Whisper and its model | Runs only when you ask |
| r1ch.net | When you use TwitchTest on the Network page, to download it and check for a newer version | Runs only when you use it |

Settings, logs and reports stay on your PC in `%APPDATA%\SmileBooster`.

### The download site

The site at app.smileserver.uk has no analytics, no ads and no cookies. Your
browser asks GitHub for the latest version and the download count. If you post
a review, the name, stars and text you write are shown to everyone. To allow
one review a day from each visitor, the site keeps a one-way code made from
your address, never the address itself. Reviews can be hidden or deleted by the
site's owner.

## Changes to your system

Smile Booster only changes system settings when you press the button for it,
and it shows what will change first. Network fixes, the PC optimizer and the
protection fixes keep a copy of the old settings so you can undo them.

## Uninstall

Settings → Apps → Installed apps → Smile Booster → Uninstall. This removes
the app, its shortcuts and its scheduled tasks (including starting with
Windows), and asks whether to delete your settings too. The PawnIO driver stays,
because other programs can use it; it can be removed from Installed apps.
