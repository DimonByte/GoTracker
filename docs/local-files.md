[← Back to the README](../README.md)

# Your files: watch & read

Link a file or folder to an entry (for example *D:\Anime\Darling in the FranXX*) and GoTracker lists the episodes or files in it:
- **Built-in player** (MP4/WebM/most MKV). An episode is marked watched once you pass 85%, and the next one plays automatically. Speed 0.5×–3×, subtitle tracks, your own `.srt`/`.vtt`, subtitle size and sync offset, switching between versions of the same episode (1080p / 720p…), picture-in-picture, theatre mode, resume where you left off, and keyboard shortcuts.
- **Intros and credits**: install [FFmpeg](https://ffmpeg.org/download.html) (so `ffmpeg` runs from a terminal) and the first time you play an episode, GoTracker listens to the start and end of each video in the same folder for the sound that repeats. The player then shows **Skip intro** over the intro and **Next episode** at the end credits. It takes a minute or so per season, runs in the background, and is remembered (until a file changes). Settings → Playback can turn it off, or skip found intros without asking. If FFmpeg fails three times in a row, detection stops until GoTracker restarts and Settings → Playback shows the error.
- **Dubbed and subbed copies**: when an episode has more than one file (a dubbed and a subbed one, or two releases), the player's file list splits them into groups (*Dubbed*, *Subbed*…, named from the file or folder names). **Next** and **Previous** go by episode number and stay in the group you're watching; an episode that only exists in the other group is played from there.
- **Full screen when you press play**: Settings → Playback & sound, or the switch in the player's settings. A video that starts by itself goes full screen on your first click or key press (browsers don't allow it without one).
- **Ambient light** (player settings): a soft glow of the picture around the video, and in full screen in the bars around it.
- **Watch party**: **Watch together** under the video starts a party and gives you a link. Anyone signed in to the same GoTracker server opens it and watches the same video on their own device; play, pause and seeking move everyone, and the party shows who's watching. When the host goes to the next episode, everyone follows. Guests are sent the host's file, so they don't need it themselves. Parties live only in the server's memory and close when everyone has left.
- **Continue on another device**: where you stopped is saved on the server for each file, so another device (or the TV view) offers to carry on from there.
- A **Local files** page in the sidebar lists everything linked to files on this computer.
- **Naming**: episode numbers are read from names like `Darling in the Franxx (2018) S01E08.mkv`, `… - 08.mkv` or `Episode 8.mp4`. `SxxEyy` works best.
- **Subtitles are found automatically**: `.srt`/`.vtt` files next to the video that start with its name (`…S01E08.en.srt`), or in a `Subs`/`Subtitles` folder, matched by name, by episode number, or by a per-episode subfolder (`Subs/Show S01E08/2_English.srt`).
- **Scan media folders** (Local files page): GoTracker walks your media folders, reads titles and years from folder names (`[Group] Show (2018) [1080p]` → *Show*, 2018) and proposes links to your entries. You tick which to link.
- **Built-in reader** for EPUB, PDF and CBZ comics.
- **Open externally** in VLC, Calibre or your default app, or show the file in its folder.
- Admins choose which folders other users may link from (**Admin → Media folders**).
