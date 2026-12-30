[← Back to the README](../README.md)

# Your files: watch & read

Link a file or folder to an entry (for example *D:\Anime\Darling in the FranXX*) and GoTracker lists the episodes or files in it:
- **Built-in player** (MP4/WebM/most MKV). An episode is marked watched once you pass 85% (Admin → Streaming), and the next one plays automatically. Speed 0.25×–3×, subtitle tracks, audio tracks (V) when a file has more than one, your own `.srt`/`.vtt`, subtitle size, colours, position and sync offset (saved with your account), switching between versions of the same episode (1080p / 720p…), picture-in-picture, theatre mode, resume where you left off, and keyboard shortcuts (the list is under the player settings' *Keys* tab).
- **Notes, markers and screenshots**: save a note (O), a marker (B) or a screenshot (P) at a moment; they show under the video and on the entry, and take you back to that moment.
- **Sleep timer, loop and frame by frame** (player settings, *Playback*): pause at the end of the episode or after 15, 30 or 60 minutes; loop a part (A at the start, A at the end); step one frame with , and . while paused.
- **"Previously on"**: when you come back to a show after two weeks or more, a card in the top right corner shows what you thought of the last episode and your notes for 15 seconds while the episode plays. Turn it off with **Don't show this again** or in Settings → Video player.
- **Intros and credits**: with FFmpeg installed ([how to set it up](#set-up-intro-and-credits-detection)), the first time you play an episode, GoTracker listens to the start and end of each video in the same folder for the sound that repeats. The player then shows **Skip intro** over the intro and **Next episode** at the end credits. It takes a minute or so per season, runs in the background, and is remembered (until a file changes). Settings → Video player can turn it off, or skip found intros without asking. If FFmpeg fails three times in a row, detection stops until GoTracker restarts and Settings → Video player shows the error.
- **Dubbed and subbed copies**: when an episode has more than one file (a dubbed and a subbed one, or two releases), the player's file list splits them into groups (*Dubbed*, *Subbed*…, named from the file or folder names). **Next** and **Previous** go by episode number and stay in the group you're watching; an episode that only exists in the other group is played from there.
- **Full screen when you press play**: Settings → Video player, or the switch in the player's settings. A video that starts by itself goes full screen on your first click or key press (browsers don't allow it without one).
- **Ambient light** (player settings): a soft glow of the picture around the video, and in full screen in the bars around it.
- **Watch party**: **Watch together** under the video starts a party and gives you a link. Anyone signed in to the same GoTracker server opens it and watches the same video on their own device; play, pause and seeking move everyone, and the party shows who's watching. When the host goes to the next episode, everyone follows. Guests are sent the host's file, so they don't need it themselves. Parties live only in the server's memory and close when everyone has left. While somebody's video is loading the others wait for them, 15 seconds at most, or until someone presses play. Small differences are closed by playing a touch faster or slower instead of jumping. Everyone plays at normal speed.
- **Quality** (player settings): *Original* plays the file as it is. With FFmpeg installed you can also pick 1080p, 720p, 480p or 360p (never more than the file has): GoTracker converts it while it plays, in pieces of 6 seconds (HLS with fragmented MP4). It starts by itself when the browser can't play a file. Admin → Streaming turns it off, limits how many run at once and picks the graphics card.
- **Sound the browser can't play** (Dolby TrueHD, DTS, AC-3) is converted to AAC while it plays; the picture stays untouched. The converted sound is stereo.
- **HDR**: the original is sent untouched, so HDR10 and HLG videos show in HDR when the screen, the system and the browser support it. The player says which it is. In a converted quality, HDR is turned into normal colours. Dolby Vision mostly isn't supported by browsers.
- **Picture** (player settings): shape (16:9, 4:3, 16:10, 2.35:1, fill, stretch or original) and zoom from 50 to 200 %, remembered for each title.
- **Cast** (player): play on a smart TV, Kodi or VLC that supports DLNA, on the same network. GoTracker must be reachable from the network (Admin → Network), and it sends the file as it is, so the TV has to support its format. Chromecast and AirPlay work through the browser that has them.
- **Continue on another device**: where you stopped is saved on the server for each file, so another device (or the TV view) offers to carry on from there.
- **Local files** (in the sidebar) lists your media folders and every title linked to files: how many, how big, and what needs a look because its drive isn't connected or its folder is empty.
- **Play now** starts with what you played last. Choosing a title with several episodes offers *Continue where you left off?* with the episode and the time.
- **Start your games**: a game's page and its cover have a Play button when the game is installed. GoTracker starts it through Steam, Epic, Ubisoft Connect, Amazon Games, itch.io, Xbox or Playnite; GOG Galaxy opens the game's page. Only from the computer GoTracker runs on.
- **Previews along the seek bar** are small pictures made ahead of time with FFmpeg, so moving along a video is quick. Admin → Streaming turns them off, limits how many videos may play at once, and turns on hardware decoding.
- **Discord** (Admin → Discord, off by default): shows what one person is playing, through the Discord app on the same computer.
- **Naming**: episode numbers are read from names like `Darling in the Franxx (2018) S01E08.mkv`, `… - 08.mkv` or `Episode 8.mp4`. `SxxEyy` works best.
- **Subtitles are found automatically**: `.srt`, `.vtt`, `.ass` and `.ssa` files next to the video that start with its name (`…S01E08.en.srt`), or in a `Subs`/`Subtitles` folder, matched by name, by episode number, or by a per-episode subfolder (`Subs/Show S01E08/2_English.srt`).
- **A repeated subtitle line shows once**: some subtitle files say the same line twice (two cues at the same time, or the line twice in one cue). The player shows it once. Switch it off with *Show a repeated line once* in the player's subtitle settings (PC and TV).
- **Damaged parts of a file are skipped**: if a video stops at the same moment and won't go on (broken frames or sound in the file), the player jumps a few seconds past it, says so on screen, writes it to GoTracker's log and sends you a notification ("Damaged part in …") with the time, once per spot. The file itself isn't changed; a fresh copy fixes it.
- **While paused**, the picture shows the title's small cover, the episode and its whole description (cut only when the screen is too short).
- **Scroll down under the player** for the title's details: description, genres, studio and cast, with a link to the full page, without stopping the video.
- **Find new files** (Local files page): GoTracker walks your media folders, reads titles and years from folder names (`[Group] Show (2018) [1080p]` → *Show*, 2018) and proposes links to your entries. You tick which to link.
- **Scans added something you don't want?** Open **Local files → Added by scans** (a scan that added something takes you there when you watch it), or right-click the cover in your library: *Hide, and skip it in scans* or *Remove, and skip it in scans*. Later scans leave that folder or game alone. In a scan's results, *Never add selected* does the same before anything is added. *Left alone* lists what is skipped; *Allow again* undoes it. Skipping a folder also skips what is inside it. Files are never changed.
- **The same title twice, such as subbed and dubbed?** Right-click the scanned one in your library (or use *More* on its page, or **Added by scans**) and choose *Link to another title…*. Its folder becomes a second folder of the title you pick, wherever it is on your disks. Episodes that are in both are listed as types (*Subbed*, *Dubbed*, or the folder's name) and the player switches between them. The title you pick keeps its own details; progress, notes, plays, copies and screenshots are joined. Scans don't add the folder again. The **Files** tab lists what is linked, with *Unlink*. A folder with the same name as a title you have (*Show* and *Show (Dubbed)*) isn't added as a title of its own: use *Link to* in the scan's results for it.
- **Built-in reader** for EPUB, PDF and CBZ comics. Its settings cover text size, zoom, font, width, colours (your own page, text and link colours, and the space around the page), picture size (*Whole picture on screen* for manga) and page position (left, centre, right). Reading a file to its end marks that chapter read, so *1 / 32 chapters* goes up by itself; files are numbered from names like `Chapter 12.cbz`, `Ch. 12.epub` or `Show - 12.cbz` (a file named only by its volume, `Vol 3`, isn't counted as a chapter). **Mark as read** at the top does it straight away.
- **Read on an e-reader too**: in **Settings → Books & e-readers**, make a key and follow the steps for your app.
  - **KOReader** keeps your place in step both ways. In a book, open *Progress sync*, choose *Custom sync server*, type the address shown in Settings, and log in with your user name and the key. It has to be the same file as the one linked to your title.
  - **The book catalogue (OPDS)** works in KOReader, Moon+ Reader, Librera, Thorium and others: browse your books there and download them.
  - **Send to a device**, beside a book, gives a short address to type into any device's browser.
  - The e-reader has to reach GoTracker: turn on **Admin → Server hosting** first.
- **Open externally** in VLC, Calibre or your default app, or show the file in its folder.
- **DVDs, Blu-rays and CDs**: put a disc in this computer's drive and GoTracker says what it is and offers to open its page (*Disc*, in the sidebar under *Local media*). The page finds the matching entry from the disc's name, with its status, progress and score beside it. If it can't tell, create an entry or link an existing one; the answer is remembered, for the other discs of the set too. Browsers can't play discs, so **Play in VLC** opens it there. Shop-bought Blu-rays are often locked and may need the player that came with the drive. Audio CDs are looked up on MusicBrainz by their track lengths (not with online services off). Only admins can use the drive until they allow someone else under **Admin → Users → Allow discs**; anyone allowed can hide it for themselves in Settings → External apps.
- **One list of folders** (Data Providers → Media folders): add a folder and say what it is. A *media folder* is scanned for one library or for everything; *another app's library* (Calibre, Playnite, Steam, Epic, GOG) is read for its titles. A folder of `.nfo`, ComicInfo or EPUB files can also be read for details only, on top of the media folders.
- **Scroll over the volume slider** to turn the sound up or down.
- **Only this computer's details**: tick it on a folder under Data Providers → Media folders, and new titles from that folder are filled in from Calibre, Playnite, installed games, `.nfo`, ComicInfo or EPUB files, without looking anything up online.
- Admins choose which folders other users may link from (**Data Providers → Media folders**).

## Set up intro and credits detection

GoTracker compares the sound of a season's episodes: what repeats near the start is the intro, and what repeats near the end is the credits. It all happens on the computer GoTracker runs on, and nothing is sent anywhere. [FFmpeg](https://ffmpeg.org/download.html) reads the sound out of the videos; GoTracker doesn't include it.

1. **Install FFmpeg** on that computer.

   | System | Command |
   |---|---|
   | Windows | `winget install Gyan.FFmpeg` |
   | macOS ([Homebrew](https://brew.sh)) | `brew install ffmpeg` |
   | Debian, Ubuntu | `sudo apt install ffmpeg` |
   | Fedora | `sudo dnf install ffmpeg-free` |
   | Arch | `sudo pacman -S ffmpeg` |
   | [Docker image](docker.md) | already in it |

   Downloaded a zip for Windows instead? Unpack it somewhere it can stay (`C:\ffmpeg`), then search the Start menu for *environment variables*, edit **Path** and add the folder with `ffmpeg.exe` in it (`C:\ffmpeg\bin`).
2. **Check it.** Open a *new* terminal and run `ffmpeg -version`. If it says the command isn't found, the folder isn't in Path yet.
3. **Restart GoTracker**: it looks for FFmpeg once, when it starts. On Windows, sign out and in again if it still doesn't see it.
4. **Settings → Video player → Intros, credits and the next episode** should now say *FFmpeg found*. Keep **Find intros and end credits** ticked. In the same place:
   - **Skip a found intro without asking** jumps by itself after a five-second countdown.
   - **Skip starts … seconds early** shows the button a little before the intro.
   - **Find intros now** goes through every season you have linked, rather than waiting until you play one.

**When nothing is found**: it needs at least two episodes of the season in one folder, with the same opening. A first episode without the opening, a season whose opening changes, or a film has nothing to compare. The plain *Skip intro* jump (how many seconds is in the same settings) still works for those.

**When it stops**: after FFmpeg fails three times in a row, detection waits until GoTracker restarts, and the settings show FFmpeg's last error.
