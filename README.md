# SoYes for Mac

[SoYes website](https://soyes.app/) · [Screenshots](https://soyes.app/#screenshots) · [All downloads](https://soyes.app/#downloads)

**One player for your NAS and your Sonos rooms.** Start a mix, pick up a podcast or move the music to the kitchen from the playback menu.

**[Download SoYes 0.1.0 for Mac · Universal installer](https://github.com/smartdevuk/SoYes-Mac/raw/refs/heads/main/downloads/SoYes-0.1.0-mac-universal.pkg)** · [SHA-256](downloads/SHA256SUMS) · [Setup guide](GUIDE.md)

Built for Apple Silicon and Intel Macs running macOS 13 Ventura or later. This is a cross-built preview. The app is ad-hoc signed. The package is unsigned and has no Apple notarization. Gatekeeper may block it. Read [Apple’s guidance](https://support.apple.com/en-gb/102445) or [build it from source](BUILD.md) if you prefer.

[![SoYes with Quick Play, room volumes, the queue and recently played media](docs/home.png)](docs/home.png)

## First listen

1. Open the package to install **SoYes** in **Applications**. The player uses AppKit and the system WebKit. It includes its own local controller.
2. Connect to your home Wi-Fi, launch SoYes and allow local network access when prompted. If **Speakers** stays empty, enter one Sonos speaker’s IPv4 address and click **Discover**. Select **This Mac** for local playback.
3. In **Settings → Add music**, choose a folder or enter a share such as `//NAS/Music`. Click **Save & scan**. Finder handles network sign-in. Add audiobooks as a separate folder.
4. If Sonos can already read the share, check the **Sonos path** and leave direct access enabled. Otherwise switch it off and keep SoYes open while your Mac streams.
5. Check the output and volume before starting a **Quick Play** mix. Right-click a mix to preview the selection or save a playlist.

[![A mounted Finder library folder and its matching Sonos path](docs/settings.png)](docs/settings.png)

### A library beyond the speaker index

SoYes scans the folders itself. It can find music beyond the [65,000-track limit of the Sonos music library](https://support.sonos.com/en-gb/article/missing-tracks-or-albums-in-sonos-music-library). Browse during a scan, reuse unchanged tags on the next pass and keep cached results when the NAS is offline. No Plex server or new account is required.

- **Quick Play** rotates artists across up to 24 tracks. Try Indie, UK indie, Rock, Pop, Classical and All songs. Summer and Christmas appear in season when matching music is available.
- **Recently played** brings songs, stations, mixes, playlists, episodes and books back to the home screen. Playback positions and bookmarks stay on this Mac.
- **Podcasts** supports show search, RSS or Atom addresses, OPML import and export, episode notes and published chapters. Transfer subscriptions from SoYes for Android using OPML.
- **Radio** combines stations saved on Sonos with local favourites, direct streams and the Radio Browser directory.
- **Queue** supports play next, append, drag to reorder, remove and save. Play now replaces the current music queue. A live stream can play separately from it.
- **Mac shortcuts** open Settings with ⌘, and search with ⌘K. The Playback menu controls the active output, rooms and queue.

### Group, move or switch

Click a room name to control it. Click **+** to have it join the playing group. Click **Group & move → Move here** to move the sound out of the selected room and into another. The other rooms in the original group keep playing. Save regular room combinations as presets.

[![The room mixer with individual volumes and Move here controls](docs/rooms.png)](docs/rooms.png)

### System controls

Adjust bass, treble, balance, loudness, sleep timers, crossfade and alarms. Rename a room, view speaker details and refresh or schedule the Sonos library index. Compatible speakers expose additional settings for TV, line-in, speech enhancement, night sound, an existing Trueplay profile, subwoofers and surrounds.

[![System view showing the selected speaker, sound controls, alarms and library tools](docs/system.png)](docs/system.png)

### What to expect from this preview

Screenshots show the player with fictional listening data and rooms. The Linux-hosted tests cover a synthetic 95,001-track catalogue, simulated Sonos commands, both Mach-O architectures, installer extraction and audio playback with generated WAV files in Chromium. The Mac window, Finder sign-in, Gatekeeper and a physical Sonos system still need verification on a Mac.

SoYes controls an existing household. Keep the official Sonos app for adding products, stereo or home cinema setup, firmware, Wi-Fi, Trueplay measurement, service accounts, music share credentials and ownership changes. Service catalogues, DRM, model restrictions and speaker queue or codec limits still apply. Listening history and playlists stay on the device.

**Shortcuts** · ⌘K searches · G opens rooms · Q opens the queue · Space plays or pauses · ? shows the full list.

[Build, test and package](BUILD.md) · [Third-party notices](NOTICES.txt) · [Windows](https://github.com/smartdevuk/SoYes) · [Linux and Chromebook](https://github.com/smartdevuk/SoYes-Linux)

SoYes is an independent project. It is unaffiliated with Sonos, Inc.
