# Listening with SoYes on Mac

Download the [universal Mac installer](https://github.com/smartdevuk/SoYes-Mac/raw/refs/heads/main/downloads/SoYes-3.5.1-mac-universal.pkg) on macOS 13 or later. Both Intel and Apple Silicon are included. Close any existing copy before installing an update.

This release has an ad-hoc app signature, an unsigned installer and no notarization. macOS may block it. Review [Apple’s instructions on opening software safely](https://support.apple.com/en-gb/102445) before deciding whether to proceed. You can also [build locally](BUILD.md). The package places SoYes.app in Applications without adding startup items or running install scripts.

## Connect speakers

Open **Applications → SoYes** and choose **Speakers**. Allow local network access if macOS asks. Discovery runs on private IPv4 interfaces. If necessary, type the IPv4 address of one speaker from your router’s connected device list and choose **Discover**. SoYes can use it to find other rooms and remembers the address after a successful manual connection.

If nothing appears, check that both devices are on the same home network. Guest Wi-Fi, client isolation, VPN routing and a firewall can interfere with discovery. Allow the app on trusted private networks only. No router port forwarding is required.

- Click a room name to select it. This changes the controls without moving sound.
- Click **+** to join that room to the selected group. Click its tick to separate it. Group changes happen immediately.
- Press **G** for **Move here**. SoYes asks the destination to join first, then releases the original room. A room leading a separate group must be ungrouped before it can join. A failed handoff can leave both rooms together. Check the ticks before trying again.
- Adjust one room with its own slider. The bottom slider adjusts the selected group. Check each room’s level before grouping.
- **Save current** stores the group by speaker identifiers. A preset changes membership and leaves volume alone.
- **This Mac** is a separate player. Switching controls between Mac and Sonos does not stop either player. Local audio cannot join a Sonos group.

## A few minutes or a whole evening

**Quick Play → Fit to time** chooses whole songs for a 10–60 minute window. Pick a mix and a length, then select **Preview**. The time beside the title is the sum of the selected tracks. Change the length, use **New mix** to draw a different sample or save the result as a playlist. SoYes prefers songs outside the last 50 tracks in its local history when the fit is close. It skips unknown lengths and duplicate artist/title pairs. Crossfade, repeat, interruptions and inaccurate tags can change the finish time.

**Full queue** shows estimated start times for loaded tracks after the current song during sequential playback. Estimates stop at unknown lengths. Shuffled queues, live streams and paused playback have no prediction.

## Around the house

**Speakers → Rooms** shows a card for each group when there is more than one. Select a card to control that group or use its play button. **Pause all** asks before sending commands. A live station may stop.

**Quiet for a moment** lowers audible rooms in the selected group to about one third of their levels. Use **Restore volume** in the same group to bring them back. Press **V** outside a text field to lower or restore the selected Sonos group from any page. Speakers that moved, were muted or no longer have the lowered level are skipped. The app keeps this temporary memory only while it is running.

**Speakers → Scenes → Save this group** saves the current members, individual levels and optional EQ, music and sleep timer. For example, make a breakfast scene for the kitchen and living room with a saved playlist. Pick **Keep current source** to leave playback in the main room unchanged. Saved scenes also appear on Home.

When running a scene, check the proposed changes. Extra members may leave the main group. A room leading an unrelated group must be separated first. Music can replace the queue. Muted rooms stay muted. If a speaker drops off the network, check the group before retrying because some changes may already have completed.

## Listen together

Use **Speakers → Listen together** on a trusted home network. Select a Sonos room first. Choose either or both of the following options.

- **Guest votes** shares up to 100 songs from a Quick Play mix or 500 indexed tracks from one playlist. Scan the guest code on a phone. Each device address gets three votes. Tap a heart again to withdraw it. Only the host can add a pick with **Queue** or **Play next**. Adding a song releases its votes. A vote by itself never interrupts playback.
- **Tablet remote** opens a touch player in a browser on iPad, Android or another computer. It can play, pause, skip, view upcoming songs and, if enabled, request group volume up to your chosen value. This limit applies to that remote’s requests. Individual speaker levels and other controllers can differ. **Show player only** hides the list. If you also enabled voting, the remote can vote too.

Choose **Start sharing** and give each person the correct code. SoYes creates a temporary web address on this computer. Keep it awake and on the same private network as the speakers and guests. Guest-network isolation, VPNs, container networking and firewall rules can prevent access. Never forward this port to the internet.

The room name, current song and selected list are visible to people with a link. The remote can also see upcoming songs from the active queue. The local HTTP connection is unencrypted. Links are secret and disappear from the browser address bar after opening. Refreshing the page requires another scan. Voting uses the device address in memory. People sharing one address share a vote allowance.

The **Sharing** indicator in the top bar takes you back to this session. **End sharing** disables both codes. Closing the desktop app or reaching four hours ends access too. The Sonos queue stays in place. Changes to group membership suspend remote commands. End the link before regrouping or changing networks.

## Check for updates

Open **Settings → Check for updates**. SoYes asks GitHub for the latest public release of this desktop app. You can enable **Check daily while SoYes is open**. This is off by default. A small mint dot beside Settings means a newer release is available. Choose **View** to read the notes and download from GitHub.

You decide when to install. Close SoYes before updating. Checking for a version does not download an installer or send your library, listening history, speaker details or credentials. GitHub receives a normal HTTPS request, including your IP address. An offline check keeps the last known result.

## Video sync

1. Select your rooms and check their volume. Open **Video** in the sidebar and choose **Try the 20s clip**, drop in a local file or use **Command+O**. Try H.264 MP4 with stereo AAC. Format support depends on the system decoder.
2. **Connect soundtrack** replaces the group’s current source with a temporary MP3 stream. Only sound goes to the speakers. The picture stays on this computer. Keep SoYes open.
3. Choose **Measure**. Tap **I hear it** at the first note of each of three double chimes. SoYes uses the middle tap time, allowing about 180 ms for reaction. Choose **Check timing** to compare the first note with a flash. If you see the flash first, choose **Later**. If you hear the note first, choose **Earlier**.
4. Apply the result and press **Play**. In the test clip the chime should coincide with the dot crossing the centre. Set the delay in 10 ms steps from 0 to 8 seconds or use the 50 ms buttons. SoYes remembers this setting for the main room.

**Syncing with Sonos** counts down in seconds and milliseconds when you play, resume or jump during playback. The ring empties as the picture gets ready to move. Connecting to a room or finding a video frame can take extra time. While paused, you can jump to a new frame and stay there until you choose **Play**.

Drag the timeline to preview a frame. Release once to jump. The picture holds at the new position while sound already in the speaker buffer finishes. A pause also takes time to reach the speakers. Recheck after regrouping or changing networks. Closing the player ends the temporary stream. The previous source does not resume automatically.

| Control | Action |
| --- | --- |
| Double-click or **F** | Enter or leave full screen |
| **Esc** | Leave full screen, then close the player |
| **J** / **L** or left / right | Skip 10 seconds. Hold Shift to skip one minute |
| **K** or click the picture | Play or pause |
| **0** to **9** | Jump to the start or a tenth of the film |
| **M** | Mute or unmute the selected rooms |
| **C** | Load a local UTF-8 SRT or WebVTT subtitle file, then toggle it |

### Watch YouTube in SoYes

1. Choose your Sonos room or group and check the volume. Open **Video**, type a title and choose **Search YouTube**. Pick a result by thumbnail, channel and duration. You can also paste a YouTube link and choose **Open video**. Links with a start time, such as `?t=1m30s`, start there.
2. Check the room on the confirmation screen. Browsing leaves the music alone. **Play on** or **Measure** replaces the selected room’s current source with the temporary soundtrack.
3. For a first listen, choose **Measure → Play first cue**. Tap **I hear it** on the first note of each of the three double chimes. Use **Check timing** to compare the flash and the note. Choose **Later** if the flash comes first, **Earlier** if you hear the note first. Apply the result and press **Play**.
4. You can also choose **Measure** during playback. The video pauses for the test. SoYes saves the picture delay separately for YouTube in the main room, up to **7 seconds**. If you reached the previous limit, measure again or set the slider to your reading. For example, 5.4 seconds is **5400 ms**.
5. Drag the timeline to jump or skip ten seconds at a time. After a jump the player waits for the new picture before sending more sound. Audio already buffered by the speakers can take a moment to finish. Close the player to return to your results.

If a public result opens but YouTube refuses the picture or sound, SoYes now checks for fresh streams once. Both tracks must work before you can choose **Play on** or **Measure**. If the service asks for sign-in or pauses requests, the player stops. You don't need to restart SoYes to try another recording.

YouTube receives submitted searches and video IDs. Thumbnails and streams load from Google’s servers. SoYes uses an unofficial, signed-out interface that can change. It needs a recorded public video with a compatible H.264 picture and AAC soundtrack. Live streams, protected videos and videos that require signing in are unavailable. Some public videos can also be unavailable on a particular connection. If a stream fails to open, choose **Try again** when offered or select another result. Keep the player open. Only the soundtrack goes to Sonos over local HTTP. Use a trusted network. The player needs no microphone, account or tab sharing.

### Watch a browser tab (beta)

1. For another site, open a video in a desktop Chrome or Edge tab. Pause the source while you connect. In SoYes open **Video → Other browser tabs**.
2. Choose **Open tab player**. If the default browser is unsupported, use **Copy link** and paste it into desktop Chrome or Edge on this computer. The private link works once for five minutes.
3. Choose **a single tab** and turn on **Share tab audio**. Connecting replaces the selected rooms’ playback. Once the player says **Live**, press play in the original tab and return to the SoYes browser player. Control the source in its own tab.
4. Adjust the picture by up to **7 seconds** in the tab player. The starting value comes from the main room, capped at seven seconds. The browser adds some processing time. If you see an action first, increase the delay. If you hear it first, reduce it.
5. To check timing on the live connection, pause the original tab and choose **Check timing → Play test note**. If the ring lights up first, choose **Ring first**. If the note comes first, choose **Sound first**. Repeat as needed and choose **Done**. The adjustment lasts for this player session. Use **−** or **+** to change the delay by 50 ms while watching. Press **F** for full screen.
6. Choose **Stop sharing** in the player or in SoYes. Closing SoYes also closes the relay.

The browser asks for access to a tab you choose. It processes the picture in a short rolling memory buffer and sends only the soundtrack to Sonos via this computer. No microphone or recording file is needed. The original site runs in the browser with its own controls and account settings. Share only content you have permission to use. Protected media, some browsers and rooms with longer delays may not work. Keep the player tab in front while watching.

## Music and audiobooks

Open **Settings → Add music**. Use one of these options.

- **Network share** — Enter `//NAS/Music` or `smb://NAS/Music` with your server name or private IPv4 address. Windows-style backslashes are accepted too. Click **Save & scan** and use Finder’s sign-in prompt. Never type a username or password in the path.
- **Already connected** — Choose a folder from Finder’s Locations with the folder button. SoYes looks up the SMB share behind the selected folder. Check the suggested **Sonos path**. For example, a folder at `/Volumes/Music/Jazz` may need `//NAS/Music/Jazz`. Use the server name as configured in Sonos.
- **Local files** — Select any readable folder on your Mac. Leave **Sonos path** empty. Your Mac can also play files on mounted shares.

If the connection prompt closes without a mount, use **Finder → Go → Connect to Server** (⌘K in Finder), enter `smb://NAS/Music`, sign in and then pick the mounted folder in SoYes. An automatic rescan avoids network sign-in prompts and keeps cached entries for missing volumes. If a mounted volume has a new name, update the folder selection. Allow access to selected network or removable volumes when macOS asks.

Use **Add audiobooks** for a separate book folder. Avoid adding the same files through multiple roots. Removing a root drops it from the index and leaves files on disk alone. M3U playlists with network paths can use the **Sonos path** mappings.

The initial tag and artwork scan can take a long time over Wi-Fi. Leave SoYes open. It checkpoints a large import and shows the file count in Settings. Subsequent scans reuse metadata. Unavailable folders retain earlier entries until a successful scan. Open Settings to see any folder errors. A rescan here is separate from a Sonos index update in **System**.

Music can be browsed by album, artist, song, folder, genre and decade. Quick Play uses tags, artist names and seasonal keywords. Missing or inconsistent tags affect matching. M3U and M3U8 playlists must refer to indexed music files. Cover images can come from tags or artwork files such as cover.jpg and folder.jpg.

SoYes finds the audio files independently of the speakers’ index. A playback request can send up to 1,000 entries to the queue at once. For large collections, open a collection and choose a page. Speaker capacity still applies. **Play now** starts a new music queue. **Play next** and **Add to queue** preserve the existing queue. Save a queue as a local playlist to retain durable references to your indexed files.

The position strip uses measured loudness for eligible MP3, FLAC or PCM WAV files. Long files, unavailable audio and unsupported formats use a repeating progress graphic. Click or drag the strip to seek when a duration is available. Some streams do not support seeking.

For an audiobook, choose a book or folder to start its chapters in order. Select a chapter to start there. **Continue** shows partially played chapters. The bookmark icon in the player saves the current position in **Recently played**. DRM-protected downloads are unsupported. M4B support depends on the underlying codec and player. SoYes treats an audiobook file as one track.

### Two ways to reach the speakers

**Direct shares** are enabled by default. If the speakers already know the network share and its login, they can read the selected files from the NAS. The queue can continue when the computer sleeps. Add or change share credentials in the official Sonos app. Finder manages the sign-in credentials separately from Sonos.

**Streaming through this Mac** is used for local or unmapped folders and when direct sharing is switched off. Allow incoming connections on your trusted home network if macOS asks. SoYes selects a private network interface and an available port for the speaker. Keep the Mac awake and the app open. Quitting SoYes invalidates temporary queue links. Start playback again after reopening. The app does not transcode audio.

## Podcasts and radio

Export subscriptions from SoYes for Android or another podcast app. Copy the OPML file to a folder accessible from your Mac and choose **Podcasts → Import OPML**. Alternatively, enter a show name or feed URL, choose **Search**, open a show and subscribe. SoYes refreshes stale subscriptions while running and can import up to 300 feeds. Episode availability follows the publisher’s feed.

Click an episode cover to play, or its title for notes, published chapters and resume controls. If direct playback fails, choose **Play via this Mac** in the episode menu. Playback speed is available on this Mac. A podcast sent to Sonos plays at normal speed. Stream compatibility and seeking vary by publisher.

Use **Radio** to search UK or worldwide stations or paste a direct audio URL. A station’s website address is usually different from its stream URL. Use the heart to save a local shortcut. **Sonos library** lists favourites, stations, radio shows, playlists and the native music index supplied by the speaker. A service shortcut that cannot be played directly may offer **Find episodes**. Some services require their original app.

## Storage and connections

SoYes stores library metadata, preferences, bookmarks, playlists, subscriptions and history under `~/Library/Application Support/SoYes`. These files can contain private addresses or subscription links. Keep them and OPML exports private. Copy the folder while the app is closed to back it up. The original audio stays where it is.

Control traffic and local audio use local HTTP. The controller window is served on a temporary loopback address. A separate media listener opens on the speaker-facing private network interface when required, with random links checked against known speaker addresses. No control API is forwarded. Direct mode passes network paths to the speakers. A direct podcast or radio URL can include a token and is sent to the selected speaker.

Directory searches contact Apple Podcasts or Radio Browser. Subscriptions, notes, images and streams contact their publishers. Normal music library searches run locally. Speaker administration changes the actual system. Alarm edits and changes to speaker buttons, room names and sound settings affect other controllers too.

## Mac controls and removal

Use **⌘K** to search, **⌘,** for Settings, **Space** to play or pause, **G** for rooms, **Q** for the queue and **?** for more shortcuts. The **Playback** menu offers Play or Pause (⌘P), Previous (⌘[), Next (⌘]), Rooms (⌘G) and Queue (⌘J). Closing the window quits the player. A speaker reading a direct share or radio stream can continue playing.

To remove SoYes, quit and move SoYes.app from Applications to the Bin. Your index, playlists and settings remain in your user profile. To back them up, copy the SoYes folder from Application Support while the app is closed. Eject network volumes separately in Finder when finished.
