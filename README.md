# SoYes for Mac

[SoYes website](https://soyes.app/) · [Screenshots](https://soyes.app/#screenshots) · [All releases](https://github.com/smartdevuk/SoYes-Mac/releases)

Free and open source. [MIT licence](LICENSE) for SoYes code. No SoYes account or subscription is required.

**One player for your NAS and your Sonos rooms.** Start a mix, pick up a podcast or move the music to the kitchen from the playback menu.

**[Download SoYes 3.5.0 for Mac · Universal installer](https://github.com/smartdevuk/SoYes-Mac/releases/download/v3.5.0/SoYes-3.5.0-mac-universal.pkg)** · [SHA-256](downloads/SHA256SUMS) · [Setup guide](GUIDE.md)

Built for Apple Silicon and Intel Macs running macOS 13 Ventura or later. The app is ad-hoc signed. The package is unsigned and has no Apple notarization. Gatekeeper may block it. Read [Apple’s guidance](https://support.apple.com/en-gb/102445) or [build it from source](BUILD.md) if you prefer.

[![SoYes with Quick Play, room volumes, the queue and recently played media](docs/home.png)](docs/home.png)

## First listen

1. Open the package to install **SoYes** in **Applications**. The player uses AppKit and the system WebKit. It includes its own local controller.
2. Connect to your home Wi-Fi, launch SoYes and allow local network access when prompted. If **Speakers** stays empty, enter one Sonos speaker’s IPv4 address and click **Discover**. Select **This Mac** for local playback.
3. In **Settings → Add music**, choose a folder or enter a share such as `//NAS/Music`. Click **Save & scan**. Finder handles network sign-in. Add audiobooks as a separate folder.
4. If Sonos can already read the share, check the **Sonos path** and leave direct access enabled. Otherwise switch it off and keep SoYes open while your Mac streams.
5. Check the output and volume before starting a **Quick Play** mix. Right-click a mix to preview the selection or save a playlist.

[![A mounted Finder library folder and its matching Sonos path](docs/settings.png)](docs/settings.png)

**[Check for updates](GUIDE.md#check-for-updates)** in Settings. Optionally check once a day while SoYes is open. You choose when to install a release.

## A few things to try

- **Fit a mix to the time you have.** Pick 20 minutes in Quick Play. SoYes chooses whole songs from your library, shows the total and lets you save the result. See estimated start times in a normal playing queue.
- **Answer the door.** Press **V** to turn the playing group down for a moment. Press it again to restore just the rooms that still have the quieter levels.
- **Set up breakfast once.** Save your rooms, volumes, optional music, EQ and sleep timer in a scene. Review the changes before moving rooms or raising levels.
- **See what’s playing around the house.** Open **Speakers** for separate playback controls, or confirm **Pause all**.
- **Watch with Sonos.** Open **Video** for YouTube and local files, full screen, preview scrubbing, subtitles and [room-by-room timing](GUIDE.md#video-sync). You can also share a browser tab.

[![SoYes planning a mix with whole tracks to fit 15 minutes](docs/timed.png)](docs/timed.png)

## Watch with Sonos

[![SoYes Video with YouTube search, selected rooms and local video controls](docs/video.png)](docs/video.png)

Choose **Video → Try the 20s clip** to check lip sync without downloading a file. Check the room volume, connect the soundtrack and use **Measure** for a starting estimate. Connecting replaces the current source. You can also [download the timing clip](docs/SoYes-Sync-Check.mp4).

The chime should sound as the dot crosses the centre. If the dot gets there first, delay the picture a little more. If you hear the chime first, bring it forward. SoYes remembers the setting for the main room. [How it works and what can affect it](GUIDE.md#video-sync)

**Syncing with Sonos** shows how long until the picture starts. Watch the ring count down in seconds and milliseconds after pressing Play or jumping to another scene. This works for both local files and YouTube.

[![The SoYes player counting down to the start of the picture with a 5400 ms room delay](docs/film.png)](docs/film.png)

**[Watch YouTube in SoYes](GUIDE.md#watch-youtube-in-soyes).** Choose a room and open **Video**. Search by name or paste a link, including a start time. Pick a video and choose **Measure** to match three chimes to your speakers, or **Play on** to start watching. Switch to full screen, scrub or jump ten seconds in either direction. Your YouTube picture delay is saved per room, up to seven seconds.

Public recordings play directly in the SoYes player. The signed-out interface is unofficial and some videos may be unavailable. For another website, see [sharing a browser tab](GUIDE.md#watch-a-browser-tab-beta).

## Listen together

Use **Speakers → Listen together** on a trusted home network. Share a mix or playlist. Friends scan a code and vote from a browser. Only you can put a pick in the Sonos queue. No guest account, app download or hosted room is needed.

Want a kitchen remote? Give a trusted person the separate **Tablet remote** code. Use an iPad, an Android tablet or a phone to see the queue, change tracks and request volume up to your chosen group limit. Leave the computer awake. **Sharing** takes you back to the controls from any page.

[![The responsive tablet remote with now playing, volume, queue and voting](docs/tablet.png)](docs/tablet.png)

Anyone with a link on the network has its permissions. Local HTTP is unencrypted. End sharing to revoke both codes. They also expire after four hours. [How sharing works](GUIDE.md#listen-together) · [Guest view](docs/guest.png) · [Host view](docs/together.png) · [Room scene](docs/scene.png)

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

### Testing and compatibility

Screenshots show fictional listening data. Tests include a 95,001-track index, simulated speaker commands, local audio and guest sessions. The Mac workflow checks the universal package, both architectures, ad-hoc signatures, controller lifecycle and the browser remote and video player in WebKit. The installer has no Apple notarisation. Gatekeeper and Finder sign-in still need a physical Mac check. Real Sonos playback, network shares and room timing still need listening checks.

SoYes controls an existing household. Keep the official Sonos app for adding products, stereo or home cinema setup, firmware, Wi-Fi, Trueplay measurement, service accounts, music share credentials and ownership changes. Service catalogues, DRM, model restrictions and speaker queue or codec limits still apply. Listening history and playlists stay on the device.

**Shortcuts** · ⌘K searches · G opens rooms · V lowers or restores the group · Q opens the queue · Space plays or pauses · ? shows the full list.

[Build, test and package](BUILD.md) · [Third-party notices](NOTICES.txt) · [Windows](https://github.com/smartdevuk/SoYes) · [Linux and Chromebook](https://github.com/smartdevuk/SoYes-Linux)

SoYes is an independent project. It is unaffiliated with Sonos, Inc.
