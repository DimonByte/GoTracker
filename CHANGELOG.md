## 2.1.0

Compared with 2.0.0. The database gets a small update on first start (tables for plays, times through, season scores and comments, and a "shared" setting on lists); a backup is made first, as always. GoTracker is now under the MIT licence (it was the Unlicense).

### New

#### Tracking
- **Plays:** every episode, chapter or finish is logged as a play with its date and time. An entry's Activity tab lists them (remove any), and **Log a play** adds one by hand with its date. There are history pages for a title, a season (from its season card), a list, and everything (/plays).
- **Times through:** each rewatch or reread has its own start and finish dates, score and note. A new one is filled in by itself when you go Rewatching → Completed, and they can be edited on the Activity tab.
- **Rewatch / reread count** in an entry's quick bar, with − and + buttons.
- **Season scores:** rate a whole season on its card in the Seasons tab, in your own rating scale.
- **Episode Rate button** on each episode; when episode ratings are off it is greyed out and links to the setting.
- **Comments** on titles, seasons and episodes, seen by everyone on your GoTracker. Mark one as a spoiler and it stays blurred until clicked. You can delete your own (admins can delete any).
- **One-click watched** (Settings): a ✓ on covers marks a film, book or game finished, or a show's next episode watched.
- **Spoiler protection** (Settings → Appearance, off by default): the titles, descriptions, pictures, runtimes and ratings of episodes you haven't watched yet are blurred until you click them.

#### Home, library and lists
- **Next up on Home:** what you're watching or reading with its next episode or chapter, and Watched, Lists and Collect buttons right on the card.
- **Featured banner on Home:** a rotating background with the title of entries from a library you choose (Customize home → Featured; pick the library and how many), with dots and arrows. It pauses while the mouse is over it. It can show random titles (the default), "You should watch…" (planned, best rated first), "Watching now", "Rewatch?" (finished titles you scored well), "A random classic" (20+ years old and well rated), your favourites, or a bit of everything, and a tick box leaves out 18+ titles.
- **Side-by-side home sections and a visual editor:** Customize home now edits the page itself. Drag a section by its handle, give it a width (a third, half, two thirds or full) so sections sit next to each other (e.g. the activity heatmap beside Recently updated), and show or hide it with the eye. Headings, media types and item counts are still under "Headings, media types and how many items".
- **The Featured banner on library pages** (Settings → Appearance → Library banner): instead of the faint background, the top of each library shows the banner with titles from that library, sliding along to the next every few seconds.
- **Sort the compact and classic lists by clicking a column heading** (Score, Age, Year, Progress, Status, dates, Priority…); click it again to reverse. Numbers and dates start with the highest or newest.
- **Pick at random:** the dice button on a library opens a random title from your list, with a "Pick another" bar on top.
- **Shared lists:** Share on a list lets everyone on your GoTracker see it under Lists → Shared by others and add its titles (or all of them) to their own library as Planned.
- **Search on a library page can stay offline:** the top-bar search there looks in that library only (a tick box in the results turns it off), with "Can't find what you're looking for? Search online" and an always-there "Search all offline libraries".
- **The status tabs stay pinned** under the top bar as you scroll, without the banner behind them.
- **A play button on library covers**, next to favourite and add to list, for titles with local videos or music.
- **Owned badge on covers** is green for a physical copy, and cyan for digital and the rest.

#### Hover cards, tags and favourites
- **Hover cards:** your score is bold and coloured from red (0) to green (10), up to five main tags link to the rest of your titles with them, and there are Open entry and Remind me buttons, a quality badge (720p, HD, 4K, 8K) and an HDR / Dolby Vision / SDR badge for titles with video files. Ctrl + mouse wheel over the card's trailer changes its volume, and hover-card trailers can go full screen.
- **Tag cards:** resting on a tag or genre anywhere shows a few of your titles that have it and how many there are, with "See all".
- **Tags page:** hover cards and a view switch (covers, small covers or a list).
- **Tag hierarchy:** name a tag Parent/Child (e.g. Genre/Sci-fi) and Manage my tags shows it under its parent; filtering by the parent shows its children's titles too.
- **Tag search on Characters & People and Studios:** Filters has a tag or genre field, or type "#tag" in the search box (e.g. "#comfort").
- **Your top three tags** (or genres) beside the scores on an entry, with an "Add tags" link that opens the tags box.
- **"+N other tags"** after the top three tags on an entry (hover for the rest, click to edit them).
- **Favourites has tabs:** Everything, Characters, Staff & cast, Studios, Tags and Genres of your favourite titles (with how many favourites each has), and one tab for each library you have favourites in.
- **Favourite characters carry across a series:** starring Violet in Violet Evergarden also stars her in its films (same name, and the same voice actor or the same series); un-starring takes both away. Ones starred before are matched up automatically.
- **One card per favourite character:** the same character starred in several titles of a series shows once on Favourites ("+2 more", with the titles on hover), and un-starring it there removes it from all of them.

#### Adding and editing
- **Add** (was "+ Manual") has tabs (Overview, Identity, Progress, Media, People, Tags, Game, Related), a live Card / Detail preview, and **Fetch metadata**: search a metadata site and fill every field from a result without leaving the page. Edit metadata uses the same tabs, with links to the entry's Media files, History, Notes and Recommendations.
- **Game details:** developers, publishers, game modes, engine, DLC & expansions and achievements, edited on the Game tab and shown in the entry's Details. IGDB now also brings DLC, expansions, game modes and engines. Series, prequel and sequel can be noted on the Related tab.
- **New metadata sources:** PCGamingWiki (PC games: engine, modes, series, and where each game keeps its saves and settings, shown in the entry's Details; no key needed) and SteamGridDB (covers, backgrounds and logos for games, with your free API key).

#### Playing your files
- **A new video player** for your own files: the controls sit over the picture and fade out while it plays, with a seek bar with a time preview and buffered range, volume, speed, subtitles, picture-in-picture, the episode list and Next episode in one row. HDR plays where the browser and screen support it (Dolby Vision only in Safari and Edge on supported hardware). VLC (Open externally) is still there for everything else.
- **Previous / Next buttons** under the video player (Shift+N goes back a file, N forward).
- **Cast button** in the video player: casts to a Chromecast (Chrome, Edge) or an AirPlay device (Safari) through the browser.
- **Every player setting is in the player:** the subtitles button opens a panel with the track, loading a subtitle file, sync, and how subtitles look (size, colours, background, edge, position, font); a gear button opens Picture (brightness, contrast, colour, fit, ambient light), Playback (speed, episode type, version, auto-play, theatre mode) and Keys. Marker and Screenshot buttons sit in the control row, Skip intro floats over the picture, and the volume slider is always shown. All of it works in fullscreen.
- **Seek bar previews:** resting on the seek bar shows a small picture of that moment above the time, so you can find a scene. The bar is also taller and easier to grab.
- **Subtitles where you want them:** Position has a Custom option with Across / Down sliders, or drag the dotted box on the picture while the subtitles panel is open. The background is an opacity slider (0–100%).
- **Quality in Playback settings:** the file's real resolution, frame rate and bit rate, and a picker for other releases of the same episode in its folder (e.g. a 480p copy), labelled by quality. GoTracker doesn't convert videos to lower qualities itself.
- **The subtitles and settings buttons open their panel when you rest the mouse on them** (after a short moment), and it closes when you move away (clicking keeps it open).
- **Paused and left alone:** after 10 seconds paused without moving the mouse, the controls fade and the title, episode and description show on the left of the picture.
- **Play now** in the sidebar: every title with videos or music on this computer, as a library. Pick one to choose the episode or track (the next unwatched one first) and it opens in the player.
- **Games:** Play now runs the game's own program from its folder (instead of opening the folder), and entries have an "Open folder location" button.
- **Open file externally** on videos and music opens VLC when no player is set in Settings → External apps, and picks the next episode in a folder.

#### TV view, sounds and appearance
- **TV view** (the picker in the top bar, saved on this device): a bigger layout moved around with the arrow keys, a TV remote or a game controller (D-pad or stick to move, A to open, B to go back, Start to search, the shoulder buttons to page). Plugging in a controller switches to it.
- **Sound effects are files now**, and the TV view has its own: moving to the next item, resting on a title, pressing a button, opening a title, going back, rating, ticking a box, and nowhere to move. Put a .wav, .mp3 or .ogg with the same name in the data folder's "sounds" folder to use your own (no restart needed). Settings → Sound effects lists them with a play button each.
- **Liquid Glass** is the new default theme for new accounts and the sign-in pages; everyone else keeps the theme they picked.
- **Fonts:** Settings → Appearance has font groups (System, Segoe, Inter, Rounded, Classic, Humanist, Serif, Book, Mono) or your own font names.
- **Icon styles:** Thin, Bold and Duotone, besides Mono, Colourful, Retro and Corporate.
- **Calendar bars follow your status history:** a title you paused and took up again shows as separate bars (the first ending with ⏸), and each rewatch or reread gets its own striped ↻ bar.
- **Settings → Sidebar** can hide the "Hidden" button.
- **The sidebar's Library heading** has a + that goes to Admin → Libraries → Add a library.

#### Sync, import and export
- **Two-way Trakt and Simkl sync:** press Connect on the card to sign in with a code, tick Push, and your plays, scores and Planned titles (as the watchlist) go to Trakt or Simkl as you change them. Simkl also pulls your whole library. An admin adds each app's client ID / secret once.
- **MDBList:** pulls your watchlist as Planned, and pushes what you watch, your scores and your watchlist, with your API key.
- **Webhook:** every change you make can be sent as JSON to a personal webhook address (Home Assistant, n8n, Zapier…).
- **Plex watchlist:** brings your plex.tv watchlist in as Planned, and adds new titles to Radarr (films) and Sonarr (shows) when an admin sets them up.
- **Second Plex and Jellyfin servers** can be linked next to the first.
- **Kodi scrobbling:** /api/v1/webhooks/kodi (and /generic) takes what Kodi plays, sent by an add-on or script, and marks it watched, like the Plex, Jellyfin and Emby webhooks.
- **New imports:** Backloggd, Serializd, Spotify (extended streaming history and Your Library: albums and podcasts with your listening time), RateYourMusic, Kindle highlights (My Clippings.txt: each book with its highlights and notes), Last.fm scrobbles CSV, Discogs collection and wantlist, Excel (.xlsx), Notion database CSV and plain text lists. Auto-detect recognises them.
- **New exports** (Import & Sync → Export): entries as JSON, a Markdown list by library and status, a printable page (print or save as PDF), your inventory as CSV, your IMDb ratings in IMDb's list format, and a calendar file (.ics) of episode and release dates for the next six months.
- **The GoTracker export zip** also holds your plays, times through, season scores, comments and which lists are shared, and re-importing it brings them back (without doubling anything that's already there).

#### Owned & Inventory
- **Three tabs:** Physical copies (the default), Digital copies and Other copies. Titles you marked owned without saying what copy you have are listed too, with an "Add details" button, so marking something owned and adding a copy are no longer two separate ideas.
- **Add copies from a template without leaving the page:** the Add box has an "Add it as" choice (one of your saved templates, a plain digital copy, or a copy you fill in yourself). With a template, picking a title adds the copy right there, so you can add several in a row.
- **Owned with a template:** ticking Owned in Edit entry can also put a copy in Owned & Inventory, from one of your templates (e.g. "Bedroom") or as a plain digital copy.
- **Copies added from local files** are marked "auto" and can be hidden with one button (titles whose only copy came from local files are hidden too).

#### Hosting, storage and security
- **Server mode:** start GoTracker with -server (or GOTRACKER_SERVER=1) to run it with no tray icon and no browser window, listening for other devices on 0.0.0.0:8085 unless -addr says otherwise. Stop it with Ctrl+C or your service manager.
- **Install as an app:** GoTracker can be installed from the browser (Install app / Add to Home screen). It keeps only its own scripts, styles and sounds for when the computer running it can't be reached; your pages and data are never stored by it.
- **The network button** in the top bar shows where you are: No internet (offline mode), Local PC (only this computer can connect), or Hosting · n (other devices can connect, with how many were seen in the last five minutes).
- **Image compression,** automatic and scheduled (Admin → Storage → Images), each switched on on its own: new pictures are compressed as they are downloaded, and existing images can be compressed every day, few days, week, 2 weeks or 30 days in the background. Nothing is downloaded for it, so it also runs in offline mode.
- **Keep cached pictures of titles in a library** (Admin → Storage → Cached pictures, on by default): clearing the cache removes only pictures of things nobody added (searches, browsing).
- **Refresh cached pictures** (Admin → Storage): checks library pictures for newer versions in the background while the old ones keep showing; a changed picture is swapped in the next time its entry is opened.
- **First-time setup can encrypt the whole database** straight away, with its own passphrase.

### Changes
- A cleaner look ("Console"): a flat background with no colour wash, pill-shaped buttons, chips and fields, rounder covers with soft shadows, frosted hover cards, menus, dialogs and quick status bar, and flat progress bars. Classic, 2000's and Aero keep their own style. New users start on Midnight with bold icons; a new Style guide (Settings → Appearance) shows every part.
- On an entry page the Play buttons now come first.
- TV view now has its own pages, made for a remote or a game controller: a home page whose big picture follows the title you are on, rows to continue and up next, a library with simple filters, search, and a details page with the description, cast and genres where you can play, watch the trailer, change the score, count episodes and set the status. Choosing TV view (or pressing a controller button) opens them; "PC view" at the top goes back.
- The TV view has its own player for a remote or a controller. It has big buttons, and the controls fade away while you watch. With the controls hidden, left and right jump 10 seconds and select pauses. It also has subtitles with sizes, speed, how the picture fits, other versions, an episode list, skip intro, and a countdown to the next episode. It picks up where you stopped, the same as the PC player. The details page lists the episodes on your device, and pages remember where you were when you come back.
- TV player buttons are easier to see over a bright picture. The 10-second and full-screen icons were showing as solid black.
- Built with Go 1.27.5, which fixes six security issues in Go's own web, form and JSON code.
- Game controllers in TV view: a press only counts once. Holding A while a page opened used to press something on the next page too, and a controller Windows lists twice could be ignored.
- TV view has a side menu, like a games console: press the Home or View button on a controller, M on a keyboard, or the menu button at the top left.
- The TV player starts playing by itself. If the browser blocks sound, it plays muted until you press a button.
- New setting: Settings → Appearance → Start in (the view you used last, PC view or TV view).
- The network button at the top opens a menu: Local PC only, Offline, or Server so phones, tablets and other devices on your network can connect.
- Calmer Liquid Glass: one faint glow instead of three coloured washes, and flat glass buttons. On an entry page, Play is the only filled button. The tags page filters sit on one line.
- One search box at the top: settings now show up in its results, so the separate Settings box is gone. The Settings page keeps its own.
- The sidebar hides libraries with no entries behind "Show N empty". Settings → Appearance can list them always.
- Entry page: Open folder location and Website moved into More, and "Open file externally" is no longer a second green button.
- Editor hints sit on their own line instead of in brackets, and the library's storage line is quieter until you point at it.
- Design review fixes:
  - Entry pages no longer show "Image:" or "()" with nothing after them, the age chip shows one rating, and the Trailer panel's text reads as one sentence.
  - Share and Find similar moved into More. Visibility and Background have words, and empty tabs shrink to an icon at the end.
  - Your own video beside the background waits as a still and plays while you point at it.
  - Editor: rewatches and priority sit beside the owned / favourite / private boxes, a score shows its colour in the number, and the notes boxes show examples.
  - Library: the classic list's columns line up across statuses with calmer group headers, covers show the edit and play buttons on hover, the view buttons have matching icons, and addresses leave out empty filters.
  - Sidebar groups fold from their label (Tools starts folded). The activity tick shows only while something runs, and PC / TV view moved to the user menu. Labels are sentence case at 12px or more.
  - Home: Continue leaves out what Next up shows, section titles are short, and Next up cards have Watched, Play and "I own it".
  - Tags: sort by most used or A to Z, more used tags are bigger, and auto-remove is a switch.
- TV view, round three:
  - Only libraries you watch, listen to or play show there (no books, comics or manga), and a setting shows only titles with files on this computer.
  - A Play now page in the top bar lists what starts from your files.
  - Moving up never hides the library filters under the top bar, and moving up from the top reaches the bar.
  - Animations follow "Animate despite system reduced animations".
  - Details pages play your own video behind the text, muted with a Sound button. Episodes show their picture and characters show their voice actor, and the scoring panel is smaller.
  - The player has volume, subtitle position and background, a button that hides the controls at once, and proper previous / next icons. The PC player's next button has the right icon too.
  - Search has an on-screen keyboard with results as you type, and resting the mouse on a title shows a hover card.
  - The side menu has PC view next to your name.
- New setting: sound effects only in the TV view.
- New accessibility switches: Larger text, Bigger click targets (good on touch screens) and Always show the focus outline.
- New accounts start in English (UK). Choosing English (US) is now saved as a choice of its own.
- Sound files have names that say when they play (tv-focus-title, panel-open, tv-saved…), grouped by view in Settings. Your own files with the old names still work. The TV view has five new sounds: side menu, keyboard key, player panel, video starting, and watched or saved.
- TV view: Back always goes player → title → the list you came from → home (it could bounce between a title and its player), and the side menu scrolls with the selection.
- Each library remembers its sort and direction in this browser.
- Admin: Phones & devices is now Server hosting.
- Hover card: wider, with round play buttons and more of the description. Its chips are readable on light themes.
- Aero Glass looks like Windows 7: glass frames, gradient buttons, Explorer-blue selection, tab controls and small corners. Classic dark's header and top-bar text are readable again.
- Hover card: the play buttons on the left and Open entry + Remind me on the right, in one bar under the picture, and it stays inside the window next to the screen edge.
- YouTube's rules: nothing sits on top of an embedded YouTube player any more (the Sound on button and the trailer volume moved underneath).
- Library pages have a **Playable first** button: what plays from this computer comes first, then the rest under "Not playable". It is off unless you turn it on, and remembered per library. The Hidden page has a tab for each library.
- The TV view lists only what you can play on this computer (videos and games with files here), with that title as the big picture on its home page. Settings → Appearance → *TV view: also show titles without files on this computer* brings the rest back, under "Not playable".
- Switching to the TV view opens it full screen, and going back to the PC view leaves full screen. Its sounds no longer cut off when a page changes.
- TV view: the preview on a cover opens after one second instead of three, and your file plays with sound (at the player's volume). The subtitle button in the TV player no longer squashes long subtitle names.
- Home: Next up and Continue show what you can carry on with from files on this computer (everything, when nothing has files). The TV home's Continue row too.
- Characters & People: filter by age rating, and by one title, picked from a list with its cover and description as you type.
- Add / edit entry: cast and characters, with people and characters from your other titles (picture and description) as you type; paste a cover or background from the clipboard; the year follows the release date.
- TV view: sounds play before a page changes, the stick and arrow keys jump 10 seconds without bringing the controls up, full screen comes back on your first press on each page, and the hover card also shows for the remote and plays your file or the trailer.
- The activity indicator stays in its place, and cast pictures that fail to download on the first visit are tried again.
- Smaller fixes: "1 episode" instead of "1 episodes", no "0 p" under books with no page count, the Upcoming setting on one line, Read buttons in Local files are plain and Play is green, and Website has its own icon in More.
- Fixed: the View row in the user menu pushed its neighbours out of line, and the sidebar's + for adding a library sat in the wrong place.
  - Entry page: the Play button keeps one place and width (dimmed when there's nothing to play), so Notes, review & dates never moves. Open file externally moved into More.
  - TV view: bigger text, episodes named "Episode 2" instead of file names, subtitles above the player's controls, the same status names everywhere, no title twice on the home page, a poster when there's no background picture, and Up next instead of Continue and PC view in the top bar.
- "Notes, review & dates" is tidier: the fields line up in one grid, the score guide sits under them, notes and review are side by side, and Save and Close are at the bottom. The quick edit (the pencil on a cover) gets a Cancel button, and Add an entry / Edit metadata keep their Save bar in reach while you scroll.
- **Admin → Encryption** is its own tab instead of sitting at the bottom of Database.
- **Admin → Storage** now also holds the image settings (compression, offline copies), the cache options, "Download everything for offline use" and Clean up unused data, in tidy groups; the separate Images tab is gone.
- **Incognito** moved into the user menu; the top bar shows a small indicator only while it is on.
- **User menu:** Data Providers comes after Admin Settings, and Settings is labelled "User Settings".
- **Scan media folders** is also on Data Providers → This computer.
- **"Agenda"** under the calendar is now "Coming up this month": the month's episode and release dates from today on, as a list.
- **The Featured banner is a little lower,** so large backgrounds no longer look soft, and it zooms in less.
- **Play now / Play episode N** on an entry is green.
- **Entry pages:** average scores are pills (like "You vs everyone"), the header text has a soft shadow so it reads over any background, and the quick bar puts your score after the progress so the progress bar runs the full width.
- **The local-files badge** on covers is an outlined folder for books, comics and documents and a play button for videos, games and music, in a thin green ring.
- **Linking a game folder no longer makes the game "owned":** the automatic Digital copy from local files is only added for videos, books, comics and music, where the files can be the whole thing. Installing a game doesn't mean you own it (a subscription, a demo).
- **The Activity button** in the top bar keeps finished tasks (for this browser session, the last hour) under "Finished", instead of going back to "Nothing running".
- **Big libraries in cover view are lighter on the graphics card:** the badges on covers no longer blur what is under them (each was a separate GPU layer, which could make a video in another tab stutter), only the first screenful of covers fades in, the tilt effect keeps a GPU layer only for the cover under the mouse, and covers are decoded off the main thread.

### Fixes
- **Play now opening a player without its controls** (until Shift+refresh): the browser kept an older copy of the page's script for an hour after GoTracker was updated. Script and style links now change whenever their contents do.
- **Video player controls** now hide after 2 seconds without mouse movement in fullscreen and 5 seconds in the window, with the pointer. A button you had clicked kept them up before.
- **The player's settings panel** no longer shows a scrollbar, and its sliders no longer run past its right edge.
- **Dropdowns in the video player** had dark text on a dark background in dark themes.
- **The version picker** didn't appear when an episode's other files were also its episode types.
- **Seamless scrolling:** going back to a library (Back, or opening a title and returning) loads the pages you had scrolled through again and returns to the same place, instead of the top.
- **Entry pages with your own video as the background:** its volume slider sat over the page and popped up when the mouse passed certain spots. It is now with the buttons at the top.
- **Sound effects were cut off** when a click opened another page: each page had to download the sound before it could play, and the page changed first. Sounds are now fetched as the page opens, and a link waits for one still playing (at most about half a second).
- **Video player controls on bright pictures:** the dark shading behind the title and controls was drawn behind the video, so on a white picture they couldn't be seen. It now sits over the picture.
- **Hover cards** no longer show a plain, unclickable genre line under the clickable tags; Open entry and Remind me moved to the top row beside "Watch on YouTube" / "Play here".
- **"You vs everyone"** sits with the site ratings at the top of an entry, with your score coloured from red (0) to green (10), instead of in the tags row.
- **The search box on a library page** says it searches that library only (as it does), instead of "Search … online"; it changes back when the "this library only" tick box is turned off.
- **Video player fullscreen:** F (and fullscreen when playback starts) makes only the video fullscreen, not the player with its settings underneath, and F leaves fullscreen again (as do Esc and double-clicking the picture). The other keys keep working in fullscreen.
- **The daily cleanup** kept deleting some cast and character pictures of titles in a library: those whose link has an apostrophe or quote in it (common on wikis, e.g. "O'Brien"). It now reads every picture link of every title before deciding what is unused.
- **Calendar start → finish bars** sit on the dates they cover, in lanes under the day numbers, instead of in a strip between the weeks. A bar that carries on from or into another week runs to the edge with an arrow, finished titles end with a ✓, and the month heading counts them.
- **The sidebar** no longer jumps back to the top when you click something in it.
- **Games** showed "Listen" and their files as "Audio" on Local Files; they now show Play and Game files.
- **On an entry with no cover or background,** the Cover image button and "Image:" source no longer run over the Overview tab.
- **The trailer player beside an entry** no longer covers the "Hide or blur this entry" menu (or the other menus at the top).
- **Company names with a comma** ("Extremely OK Games, Ltd.") stay in one piece in developers, publishers and studios.
- **Hover-card trailers:** YouTube's (and Niconico's) maximize button did nothing; it now goes full screen and the card stays open meanwhile.
- **Page intros** stay on one line when the window is wide enough (the library's storage line, Reminders, Calendar…): the buttons beside them move underneath instead of squeezing the text.

### For developers
- CodeQL fixes: the edit page's picture preview only uses web links (through the picture cache) or GoTracker's own pictures; starting a game uses only its linked folder (never a value from the request) and checks the program against the path guard; "back" links after removing a play or comment must be a page of this site (not "//" or "/\\").
- Local file paths (playing, subtitles, the media-file list, checking the program paths in Settings → Apps) go through one guard before anything is opened: a clean full path with no "..", rebuilt from its drive. This clears the CodeQL "uncontrolled data used in path expression" alerts.
- Database changes go through one store hook (`Store.OnUpdate`) after every saved change, which is where pushing to Trakt, Simkl, MDBList and webhooks happens; imports and sync pulls save directly and don't trigger it, so changes don't bounce back and forth.
- docs/providers.md covers Archive of Our Own, the Fanfiction / Theatre / Courses libraries, the "this computer" sources, MangaBaka, Trakt, YouTube and Niconico, and where providers are set up now. SECURITY.md notes that failing checks block pushes to main.
- docs/configuration.md documents -server / GOTRACKER_SERVER.

## 2.0.0

Compared with 1.5.0. The database gets a small update on first start (tables for notifications, reminders, episode types, hidden / blurred entries, and markers & screenshots); a backup is made first, as always.

### What happened to older versions (like 1.0)?
- After a licensing and terms-of-service review, the metadata providers that broke other services' terms of service were removed. Older versions still use them, so running them risks breaking those services' terms, and they have been taken down.

### New
- **Owned with a template:** when you tick Owned in Edit entry, "Add a copy" can also put a copy in Owned & Inventory, from one of your inventory templates (e.g. "Bedroom") or as a plain digital copy.
- **Tag search on Characters & People and Studios:** Filters has a tag or genre field (your own tags, the title's tags and genres, as in the library filter), or type "#tag" in the search box, e.g. "#comfort".
- **Previous / Next buttons under the video player** for your own files (Shift+N goes back a file, N forward, as before).
- **Image compression, automatic and scheduled** (Admin → Storage → Images), each switched on its own: new pictures are compressed as they are downloaded (covers, and cast, character and episode pictures as soon as an entry shows them), and existing images can be compressed every day, few days, week, 2 weeks or 30 days in the background. Nothing is downloaded for it, so it also runs in offline mode; the last run is shown under the setting.
- **Add owned copies from a template without leaving Owned & Inventory:** the Add box has an "Add it as" choice — one of your saved templates, a plain digital copy, or a copy you fill in yourself (which opens the entry as before). With a template, picking a title adds the copy right there, so you can add several in a row; the list updates when you close the box.
- **Keep cached pictures of titles in a library** (Admin → Storage → Cached pictures, on by default): clearing the cache then removes only pictures of things nobody added (searches, browsing) and keeps those of titles in anyone's library, whatever their status.
- **Refresh cached pictures** (Admin → Storage): checks the library pictures for newer versions in the background while the old ones keep showing; a picture that changed is swapped in the next time its entry is opened or reloaded.
- **Owned & Inventory shows one list at a time:** **Titles** (anything marked owned or with at least one copy, with ×2 on the cover when there are several copies) or **Copies** (every copy with its format, place, store and price). The totals sit next to the switch, and the inventory no longer takes the top of the page.
- **Copies added from local files are marked "auto"** and can be hidden with one button on Owned & Inventory (titles whose only copy came from local files are hidden too).
- **Admin → Encryption:** encrypting the whole database has its own tab instead of sitting at the bottom of Database.
- **Admin → Storage** now also holds the image settings (compression, offline copies), the cache options, "Download everything for offline use" and Clean up unused data, in tidy groups; the separate Images tab is gone.
- **Local files page:** paths are shown inside their media folder ("Anime/Frieren"; the full path on hover, click to copy), a folder with no files and a link that can't be reached say so with a link to fix them, the button says what it does ("Play ep 19", "Read", "Listen"), progress is shown under the status, and there is a filter, sort (title, recently changed, most files, largest) and a "Needs attention" view. Libraries without local files no longer get a tab, Clear selected appears once something is ticked, and Clear unreachable / Clear all moved to the ⋯ menu.
- **Studios** filter like a library: a tab per library, search, sort (most titles, name, your mean score, recently changed), pages, and Filters (has titles with a status, made at least N of your titles). Each studio shows your mean score of its titles.
- **Storage → Cached pictures** says what each picture is: the title it belongs to and whether it's the cover, background, a character, a person or an episode thumbnail (the file name is underneath).
- **Data Providers → Overview** has an **Applies to** column: "All users (Administrator added)" for sites set up once for the whole server, "Per user" for accounts each person links, or both.
- **Settings → Preferences: Upcoming looks ahead N days**, also used for the number on the sidebar's Upcoming button.
- **Database check at startup:** if SQLite's quick check finds damage (a failing disk, a sync tool or antivirus touching the file), admins get an error pointing to Update & repair and the backups.
- **Back button** on entry pages: goes back to the page you came from, with a short slide.
- **Activity window:** the activity icon in the top bar is always there and opens a window like the notifications one (instead of growing the bar), listing what is going on — database backups and checks, metadata, pictures, loading the YouTube / Niconico player, jobs with their progress — and warns when duplicates are waiting.
- **Duplicates** are counted in the background; the sidebar button is highlighted with how many there are.
- **Characters & People** opens on Characters, has pages ("Page 1 of 130"), the library page's search, sort and per-page choices, and filters (library, role, with or without a picture, in at least N titles, favourites). Cast names and their search buttons on an entry page open the person's or character's page.
- **Rotating library banners** (Settings → Appearance): the background art on a library page can fade to another random title's art every few seconds or minutes (0 = never).
- **Metadata services on the About page:** each site and service GoTracker can use (TMDB, MusicBrainz, Wikidata, YouTube, Niconico…), what it is used for, its licence or terms and the credit it asks for.
- **Data Providers → This computer:** media folders, the sources on this computer (Calibre, Playnite, installed Steam / Epic / GOG games) with an example path for your system and a Test button that checks the path you typed, and bringing them into your library — each in one place instead of two. "Automatic scans & sync" is now one setting group, with a choice to fill new entries only from this computer's metadata (much faster).
- **Native file and folder dialogs:** Browse opens your system's own dialog when the browser is on the computer running GoTracker (Windows, macOS, and Linux with zenity or kdialog), and the web browser elsewhere.
- **Manage lists** (Lists → Manage lists): rename, copy one list into another, merge, empty or delete lists. Deleting a list keeps its titles unless you choose to delete them too (a backup is made first).
- **Open file externally** button next to Play now on entries with local files. The local-files badge on covers is an outlined folder for books, comics and documents and a play button for videos, games and music, in a thin green ring.
- **Data Providers** in the user menu.
- **Wrapped:** look at one library at a time, more slides (the names behind your year, library by library, different titles, active days), and save or share your Wrapped as a picture.
- **Badge dates:** earned badges show when they were achieved ("Achieved 12 Jan 2026"); badges earned before this version show "Achieved by" the day dates started being kept, and "finish N" badges use the date the Nth was finished.
- **EPUB reading settings:** text size (A− / A+), zoom, line spacing, font, page width, colours (light, sepia, dark or the book's own), fit the window or scroll the page, scale pictures to fit, justify, a chapter list and full screen. The sidebar hides while reading and comes back when you leave (can be turned off).
- **First-time setup page:** after creating an account (and any time from Settings → "First-time setup"), one page for the usual first choices: language, rating system, which libraries to show, the theme and adult titles; for admins the metadata keys, YouTube key and media folders; then links to import from a file, an online account or this computer. Every step can be skipped.
- **Wikidata** as a keyless metadata source for Movies and TV: titles, dates, genres, cast and crew, runtime, episode and season counts, and the IMDb, TMDB and TVDB ids, with the opening of the Wikipedia article as the description. Wikipedia text is credited with its license (CC BY-SA 4.0) and a link to the article; a poster or logo from Wikimedia Commons is only used when Commons states its license, and shows its author and license. Requests to all Wikimedia sites share one limit, one at a time.
- **Volume slider** on the entry page video (your own files and YouTube) — YouTube hides its own slider in small players. The setting "How it starts" gains a choice where your own files start by themselves and YouTube loads but waits for you to press play.
- **Characters & People:** search also matches the titles people appear in (search "Bloom Into You" to see its characters); change a person's or character's picture (upload, link, or back to the site's), zoom it, edit their native name and description, favourite them, or remove them from the list (and show them again under "Removed").
- **Admin → Storage:** open a part to see what in it takes the most space — per title for metadata, cast and episodes, per file for images, cache and backups, per folder for linked local files — and clear items one by one. Unlinking a local file never deletes it.
- **Sidebar selection slides** to the button you click instead of jumping there (Settings → Appearance → animations, on by default). With background art on sidebar buttons, the art unblurs a little when hovered.
- **New libraries:** Fanfiction, Theatre Plays and Courses & Lectures. Fanfiction and Courses take ebooks and PDFs from the media-folder scan (like Books); Theatre and Courses take videos. Calibre books tagged as fanfiction (as FanFicFare does) go into Fanfiction.
- **Your own libraries** (Admin → Libraries): add libraries (e.g. Light Novels), choose what one entry is called, what it counts, its icon, and which built-in library's metadata sites it searches; rename or hide the built-in ones. A library can be deleted once it is empty.
- **Archive of Our Own** as a metadata source for Fanfiction: title, author, fandoms, rating, tags, chapters, words and kudos. AO3 has no API, so GoTracker reads a work's public page — only when you search, add or refresh, never the story text, and at most one page every 5 seconds.
- **Seamless scrolling:** choose it in a library's per-page menu and the next 50 load as you reach the end.
- **Filters** open as a window in the middle of the screen, with the page blurred behind it; changes apply when you press Apply.
- **Heart button** on entry pages to add or remove a favourite, and a **Background** button to view the background picture full size.
- **Add an owned copy to many entries at once:** select entries, then "Add a copy" as Digital or from one of your saved templates — a real copy in Owned & Inventory, not just the owned flag.
- **Automatic Digital copies (optional, Settings → Preferences):** when your local files are the whole entry (every episode, the book's file), a Digital copy is added to Owned & Inventory once.
- **Hover previews of your own files** can start at a random file and moment, or where you left off (the next episode, at the spot you stopped), and show what's playing in small green text ("Currently playing: Local episode 3 at 10:51"), scrolling when it's long.
- **Local Files** shows how many entries each library has there.
- **Playback & sound** is its own section in Settings (hover videos, preview sound, sound effects), instead of being under Appearance.
- **Use GoTracker from your phone** (Admin → Phones & devices): one switch lets phones and other devices on your home network connect (with the risks explained first), shows the address to open, and has step-by-step instructions for Windows, Linux, macOS and Docker firewalls and adding it to your home screen.
- **Console** (Admin → Console): what GoTracker prints in its terminal, live in the browser, with step-by-step messages (getting metadata, saving to the database, backups, exports, automatic syncs, scans) that can be turned off, and a button to save it as a text file for bug reports.
- **No trailer? Look one up** (Settings → Playback & sound): hover previews of titles without a trailer or files can find one on YouTube (through its official API, with a key an admin adds) or Niconico, searching the title plus words you choose per library ("Trailer", "Gameplay Trailer", "Book Review"…).
- **Video player options:** go fullscreen when you start playing, open the best-quality version of an episode, subtitles always on / off or in a preferred language, a "Skip intro" button (S), picture fit, brightness / contrast / colour, and an ambient-light glow around the video.
- **Purge an entry** (entry page and right-click menu): removes it as if it never existed — no history line, its activity and history go, and its metadata and pictures too when nobody else tracks it. Admins can turn this off (Admin → Features).
- **Default tab per library:** press the pin next to the status tabs and that library opens on that tab (Completed, Watching…) from then on.
- **Every status tab is shown**, even when it's empty ("Paused 0").
- **Already has a date?** Moving something to Watching or Completed that already has a start / finish date asks whether to keep it or use today — or always does one of them (Settings → Preferences).
- **Favourites can be grouped**: Movies, Anime, Manga… then Characters, Actors & voice actors, Musicians and Staff.
- **Media distribution chart** on the Statistics page (formats when looking at one library), and library icons on the Statistics tabs.
- **Entry pictures:** "Background image" (top right of the background) and "Cover image" (under the cover) menus, each able to **paste a picture from the clipboard**, and a small button to show the background full size.
- **Easier reading (optional, Settings → Appearance):** hovering the title and details on an entry page blurs and dims the background picture.
- **Notifications** (the bell at the top right): finished syncs and imports, errors (for admins) and titles you plan to watch, read or play that come out within a few days you choose, with a short pop-up when something new arrives. Each kind, or all of them, can be turned off (Settings → Preferences → Notifications).
- **Clear only part of your history:** the Activity page's Clear history button now asks how much — the last hour, today, the last week, month, year or everything.
- **Subtitles found by name:** the media folder scanner links subtitle files named like the video ("Show S01E02.en.srt", "Show S01E02 [English].ass") anywhere in the title's folder, not only next to it or in a Subs folder. ASS / SSA subtitles now work too.
- **Videos start from the beginning** when you play them again, unless you turn on "Resume where I stopped" (Settings → Playback & sound).
- **Hover previews stay open** for a moment when the mouse leaves, so you can click what's playing: "Play here" continues a local file in GoTracker's player from the same spot, "Open in my player" opens it in VLC, mpv… (on the computer running GoTracker), and trailers get a "Watch on YouTube / Niconico" link.
- **Search your library by default** (Settings → Preferences): the search box looks in your library whatever library you're in. In offline mode it always does, and says so.
- **Entry pages: Lists, Category, Duplicate and Remove are buttons next to Edit metadata**, opening their menus there, instead of filling the side column.
- **Your score's meaning in its tooltip:** hovering your score shows what that score means to you (from your score guide), e.g. "8 = Very good".
- **New themes:** Classic dark and 2000's dark, plus Ocean, Dusk, Mocha, Terminal, Paper and Mint.
- **Preview before adding:** search results have a Preview button that shows the title on GoTracker (description, cast, trailer, details) without adding it; add it from there when you're sure.
- **Search everything from the top bar:** as you type, matching titles in your library, people (cast, staff, creators), characters and genres / tags appear under the search box. A small **settings search** sits next to it. Libraries can be filtered by a person or character, and by **format**, and sorted by format.
- **Only this age rating:** the library filters can show exactly one age rating (only 17+ / M, without 18+), next to "At least".
- **Suggestions in the metadata editor:** Country, Language, Format and Status offer common values and the ones you already use; Genres, Tags, Studios, Platforms and your own tags add them with one click.
- **Clear metadata** for a whole library or for selected entries (descriptions, pictures, genres, cast, episode lists), keeping your own data.
- **Local Files:** clear all, the ticked ones or the unreachable ones from the list (your files stay where they are), a link to the media folder settings, and a **Files** count on each entry's Files tab.
- **Moved media folders:** when a title's folder can't be reached but the same folder is in one of the current media folders (a new drive letter, a moved folder), GoTracker relinks it — after saving the media folders and whenever you open Local Files.
- **Scanning the media folders** picks the library for each new item from an entry with the same title and year in any of your libraries (or a guess from the files), per row.
- **Episodes with more than one file** (Subbed and Dubbed, say): keep one of them, or keep both as types with names of your own; the player switches with **Episode type** and remembers the one you picked.
- **Tag manager** (Tags & Genres): add, rename, merge and remove your tags, remove unused ones (or automatically), and remove a genre or tag from the titles you track.
- **Reminders:** "Watch this", "Rate this" or your own note, from an entry ("Remind me") or the new Reminders page, for an hour from now, tonight, tomorrow, the weekend or any time. They ring in the bell; mark them done or snooze them.
- **Calendar bars:** each title you started and finished is a bar from its start to its finish date across the calendar, several at once in rows; still-running ones reach today. Finished entries say how long they took ("Took 3 weeks to watch").
- **Share a picture** of your progress on a title, or of your statistics and badges: download it, copy it or share it.
- **Many more badges:** binges, vintage titles, epics, shorts, sequels, countries, languages, your best year, notes, tags and local files.
- **Entry page video (optional, Settings → Playback & sound):** the official trailer, or the next episode from your files, plays beside the background picture or (for your own files) in place of it, with a button to go to it.
- **Trailers without a YouTube key:** the official trailer from AniList, Kitsu or TMDB is used, played in YouTube's own player. Titles from these sites now keep their trailer.
- **Subtitle style:** size, colour, background, outline, font, bold and position, from the player's "Aa Subtitles" menu.
- **Progress bar styles** (Settings → Appearance): the gradient bar, stepped (one step per episode) or a ring.
- **Download everything for offline use** (Admin → Images): every cover, background, cast, character, staff and episode picture at once.
- **Keep me signed in:** choose on the sign-in page for how long — until the browser closes, a day, a week, 30 or 90 days, or a year.
- **Privacy:** private searching sends top-bar searches as a form, so they stay out of the address bar and browser history; **incognito** (the crossed-out eye in the top bar) also stops searches and previews being remembered, deletes the pictures they loaded when you turn it off, and tells the browser not to keep pages.
- **More External apps settings:** a separate music player and comic / manga viewer, extra arguments for the player and reader, and the file manager used by "Show in folder"; paths that don't exist are pointed out.
- **New accounts start from `internal/core/default_settings.json`**, built into the program (the week now starts on Monday). The default library view can be any of the views.
- **When the sidebar is at the top**, the search box, Manual, Online and your profile join it in one bar.
- **Markers & screenshots:** in GoTracker's video player, 📌 Marker (B) saves the moment with a title and description, and 📷 Screenshot (P) saves the picture, optionally as a marker too. Markers sit along the time bar and in a list to jump back to. Entry pages get **Markers** and **Screenshots** tabs with counts, and a screenshot that is also a marker shows on both.
- **Screenshots page:** every screenshot and marker, as a grid, large pictures, a list or a film strip, filtered by library, title, kind and words, sorted by date, title or time. Add your own pictures there or on an entry, with or without a title.
- **Screenshots are private:** they're kept in your own folder (`data/users/<your name>/screenshots/`) and only you can open or see them.
- **Styled subtitles:** colours, bold, italics and underline from .ass / .ssa and .srt files are kept (one colour per speaker, signs…), unless you turn that off in "Aa Subtitles". The **Aa** button on the video and the **S** key open the subtitle settings, in fullscreen too.
- **Hover subtitles:** hover previews of your own files show subtitles when the file has them (following your subtitle settings).
- **Studios:** a Studios page with every studio in your library, studio search, and studio links on entry pages.
- **Search commands:** type `/a` (anime), `/m` (movies), `/b` (books), `/s` (studios), `/c` (characters & staff), `/t` (tags), `/off` (your library) and more in the search box; the icon changes to match. Type `/` for the list.
- **Find a character or person:** a search button next to each character, voice actor and staff member's favourite star copies the name and searches your library for it.
- **Find similar:** entry pages can list titles in your library with similar genres, tags and studios.
- **Hide or blur an entry:** hidden titles leave the library, home and search; blurred ones keep their place behind a blur. The **Hidden** page lists them, and adult titles that your settings hide.
- **Copy button** next to the title: copy the title, native or romaji title, title with year, score, genres or everything.
- **Sources counter** on entry pages: "Sources (10/12 downloaded · 2 issues)", the issues linking to the metadata search.
- **Local metadata sources:** your Calibre library, a Playnite export, installed Steam / Epic / GOG games, Kodi / Jellyfin .nfo files, ComicInfo in .cbz comics and .epub books can be searched like any metadata site, so adding them fills in tags, covers and descriptions from your own files. Set their paths in Data Providers; the import pages stay as they were.
- **Browse… buttons** next to every folder or file path in the settings, to pick it instead of typing it.
- **Your own library can use exactly the metadata sites you choose** (Admin → Libraries), e.g. an "All Books" library that only uses Google Books.
- **Moving library art (optional, Settings → Appearance):** the open library's sidebar button shows blurred pictures of its titles, drifting slowly.
- **More notifications:** badges you earn, titles you're in the middle of that haven't moved in a month, and failed automatic backups (for admins). Each can be turned off.
- **Calendar:** "+3 more" opens the day, a colour legend, times on episodes, ✓ on watched ones, and ← → to change month.
- **Languages:** German, French, Spanish and Japanese for the interface, with library names, statuses and messages following your language. Descriptions come in your metadata language from TMDB (English when it has no translation), Steam and MangaDex.
- **Music player:** music keeps playing when you go to another page, in a small player at the bottom; albums are grouped by artist (Artist › Album › songs, with CD / Disc folders), and the scanner finds loose songs and more formats (WMA, AIFF, APE, WavPack…).
- **Anime trailers on entry pages:** the trailer section now also shows the trailer found for hover previews.
- **Your own files on entry pages start 5 minutes in** (or where you choose in Settings → Playback & sound), past the opening.
- **New accounts** have hover videos and the entry page video on, at 5% volume.
- **Changing to a rougher rating system** (e.g. 10 points to smileys) warns first that scores you change afterwards are saved at the rougher level.
- **Characters & People** (sidebar): everyone in the cast and crew of your titles, searchable by name, character or role. Each person or character has a page in GoTracker with their picture, the titles they're in (and who they play or who plays them), the genres and tags those titles share, a search inside GoTracker, **Open externally** when the metadata site linked them, and otherwise a choice of web searches (Google, DuckDuckGo, YouTube, Wikipedia, AniList, MyAnimeList). Cast and staff on entry pages now open these pages instead of leaving GoTracker, and their search buttons search GoTracker.
- **Storage** (Admin → Storage, also linked from Settings): a chart and a table of what takes up space (metadata text, cast & characters, episode lists, the rest of the database, covers & backgrounds, cached pictures, screenshots, backups, the error log and your linked local files), with tick boxes to clear the parts that can be fetched again and an option to compact the database. The Database tab now only shows the database itself.
- **"Find similar" explained and adjustable:** the Similar page says how matches are scored, and lets you drag genres, tags and studios into the order that matters most, switch some off, leave out titles with certain tags or studios, exclude single titles, set a minimum score and keep to one library. "Why each one matched" lists the score and what they share.
- **Trailer on entry pages, on your terms:** a **Load video** button loads the player only when you ask (Settings → Playback: "Don't start it by itself"), and the Overview's Trailer section loads its player on a click. A crossed-out icon shows when no video is linked, and a warning when it can't be played any more. **Change video** lets you paste the right YouTube or Niconico link, choose "No video", or go back to automatic; refreshing metadata keeps your choice.
- **Play at start** on the hover card, next to "Play here", plays the file from the beginning.
- **The bell** shows new errors as a separate red number on the right.
- **Statistics:** "You liked these more than most" and "Everyone loved these; you didn't" have a **Show all** button, and each library's storage is shown (on its tab, and as a column in the per-library table).
- **Local metadata sources** (NFO, ComicInfo and EPUB) can each be pointed at their own folders with a **Browse…** button on Data Providers; left empty they use the media folders.
- **The local video player remembers its volume** (and mute).
- **Unsaved changes bar:** long settings forms (Settings, Data Providers, Administration) show a bar at the bottom when something has changed, with Save and Discard, and the browser warns before leaving with unsaved changes.
- **Data Providers → My metadata** is split into sites that take a key (with "Get a key" links and named key fields such as "API key" or "Client secret" instead of setting names), sites that need no key (a compact grid with a Test button each) and sources on this computer. Calibre and Playnite are one row each in the Overview.
- **Tidier pages:** a library's "Clear metadata" and "Clear library" moved into a ⋯ menu; an entry page's rarer actions (find / replace metadata, refresh, category, duplicate, remove) are in a "More" menu; Administration adds users in a compact form, keeps backups under Database, and links to Data Providers for keys and this computer's sources; Settings and Administration tabs wrap instead of scrolling, with links to other pages marked ↗.
- **Home** now starts with "Continue"; home pages still on the old default order are moved to the new one.
- **One place for each account:** AniList, Trakt, Steam, Plex and the other accounts are set up only under Data Providers → My sync & accounts. Each card shows whether it's linked, which libraries it fills and when it last synced, and has **Save & sync now** (with options for entries that already exist). Import data links there instead of asking for the same username again. Linked accounts are listed first.
- **Settings in their place:** a new **Scoring** tab (rating system, advanced scoring, the rating guide); Preferences starts with **Language & region**; Privacy has private searching and 18+ content (showing and blurring); Inventory has the Digital-copy switch; Appearance has the libraries shown in the sidebar. "Delete a library" is in each library's ⋯ menu only.
- **Administration:** the AniList API client, the Steam and Last.fm keys and the media-server switch moved to My sync & accounts ("Account sync for everyone"); the YouTube key to Global metadata; the update check to Updates.
- **Entry pages** show your status, progress and score once (in the editor), the progress bar sits next to the progress, decimal scores read the same everywhere ("2.0"), "Background image" is under More, "Remind me" is under More for finished titles, and the trailer isn't shown a second time at the bottom when it already plays at the top.

### Fixes
- **The sidebar no longer jumps back to the top** when you click something in it: it stays where you had scrolled it.
- **F leaves fullscreen again** in the video player (as do Esc and double-clicking the picture); the other keys keep working in fullscreen too.
- **Page intros stay on one line** when the window is wide enough (the library's storage line, Reminders, Calendar…): the buttons beside them move underneath instead of squeezing the text.
- **F in the video player** makes only the video fullscreen (as does fullscreen when playback starts), instead of the player with its settings underneath.
- **The daily cleanup kept deleting some cast and character pictures** of titles in a library: those whose link has an apostrophe or quote in it (common on wikis, e.g. "O'Brien"). It now reads every picture link of every title before deciding what is unused.
- **Big libraries in cover view are lighter on the graphics card:** the badges on covers no longer blur what is under them (each was a separate GPU layer, which could make a video in another tab stutter), only the first screenful of covers fades in, the tilt effect keeps a GPU layer only for the cover under the mouse, and covers are decoded off the main thread.
- **Calendar start → finish bars sit on the dates** they cover, in lanes under the day numbers, instead of in a strip between the weeks. A bar that carries on from or into another week runs to the edge with an arrow, finished titles end with a ✓, and the month heading counts them.
- **Linking a game folder no longer makes the game "owned":** the automatic Digital copy from local files is now only added for videos, books, comics and music, where the files can be the whole thing. Installing a game doesn't mean you own it (a subscription, a demo); add those with a template from Owned & Inventory → Add.
- **Hover-card trailers can go full screen:** YouTube's (and Niconico's) maximize button in a hover preview did nothing; the card now also stays open while the player is full screen.
- **Entry quick bar** (status, progress, progress bar and score) is one long bar across the page instead of squeezing onto two lines, with no gap before the score; next to a trailer it also uses the space below the video.
- **Upcoming** number in the sidebar counts only titles coming out within the Upcoming window (30 days unless you change it), the same titles the Upcoming page lists; before, it counted every future episode.
- **Crash safety:** the encrypted database, backups and re-encrypted backups are flushed to disk before they replace the old file, so a power cut or system crash while saving can't leave an empty or half-written file. The encrypted database keeps its previous copy and opens that one if the main file is damaged.
- Saving Preferences turned off "Blur 18+ covers" and reset the card size; each Settings tab now saves only its own settings.
- Design: labels with an icon line up with their fields, Browse and file-picker items use the app's icons instead of emoji, headings and buttons are styled the same everywhere, small buttons are easier to hit, corners follow each theme's roundness, placeholders and muted text have more contrast (especially in light and retro themes), warnings are calmer, long help text no longer runs the full page width, and only one "Find a setting" box shows.
- The library banner kept its rounded corners when Export / Import was opened, even with sharp corners chosen; it now follows the corner setting.
- Calibre's Test button searched for a book called "Dune" in the saved folder; it now checks the folder you typed and says how many books it found.
- A Steam path ending in "steamapps" wasn't recognised.
- Missing translations for many labels (Owned, Files, Screenshots, Activity, Remind me, Share, Settings sections…).
- Pausing the entry page video could start it again a few seconds later (GoTracker kept asking YouTube to play while it set the volume).
- Cast on entry pages: the voice actor's and the character's names are now separate links, underlined under the cursor, each with its own search button; only the favourite buttons stay below. A voice actor's page no longer shows the character's picture for anime, manga and visual novels.
- Tags on a character's page were squeezed together.
- Some random picks on the Home page didn't show their cover until hovered.
- Leaving a page now stops its videos and trailers, and cancels picture and data downloads still in progress.
- The hover card no longer opens from something you hovered before, once the cursor has rested on the top bar or sidebar for a second.
- **Studios with a space or "&" in the name** listed their titles count but showed no entries when opened (the link's "+" was escaped twice, and "&" is stored escaped).
- **Stepped and circular progress** drew oddly and the stepped bar disappeared at 100%.
- **The coloured edge of the active sidebar button** was hidden by the moving art behind the sidebar; it shows again, and the art drifts much more slowly.
- **Hover card:** moving the mouse onto it no longer switches it to the card underneath; YouTube previews follow the sound setting instead of staying muted (commands went to the wrong player address for privacy-mode videos), and a "Sound on" button shows when the browser still needs a click first.
- **Back / Forward** in the browser no longer shows a page and then fades it in again.
- **Covers that disappeared after scrolling far away** come back by themselves instead of waiting for the mouse.
- **"Clear unreachable"** on Local files only unlinks folders that are really gone: installed games (whose folders hold no videos or books) stay, and are labelled "game folder" instead of "0 files".
- **Markers** use the app's own icon instead of an emoji.
- **The Hidden page** explains what's on it.
- **Studios page pictures** load faster (downloaded covers first).
- **Hover cards** no longer close as you move the mouse onto them, and moving across other covers on the way doesn't switch them.
- **"Currently playing"** on hover cards scrolls when it's too long, so the time is always visible (it didn't move with animations reduced).
- **Hover trailers follow your preview volume** instead of staying muted: YouTube doesn't require muting, browsers only need a click on the page first.
- The **YouTube and Niconico players on entry pages** can be clicked again.
- **Saving the progress bar style** no longer goes back to the gradient bar.
- The **music waveform** shows again after leaving the Music page and coming back.
- **The music scanner missed songs** in artist folders that also held albums (Brazil.mp3, say), songs in unreadable folders' neighbours, and anything past the first 500 new folders.
- **Archive of Our Own** searches failed with "time limit exceeded": AO3 sends apps that say who they are to separate servers, which are often full. GoTracker now says so straight away, leaves AO3 alone for 10 minutes instead of retrying, and still doesn't pretend to be a browser.
- **Niconico trailer search** follows its API's rules more closely: one search at a time with a pause between them, and none for 5 minutes when niconico says it's busy. Settings explains the terms (non-commercial use, niconico's own player).
- **A Niconico trailer could still show after switching trailer search to YouTube:** the browser reused the earlier answer for a few minutes; trailer lookups are now always asked again.
- **My sync & accounts** and **Automatic scans** now say they're just for you: each person links their own accounts and sync times; metadata keys and media folders are the server-wide ones.
- **Back / Forward** no longer flashes the page before its fade-in.
- **Error messages** in notifications and the console are no longer cut off after 200 characters.
- **Hover cards** stay a little longer before hiding, and long "Currently playing" lines scroll.
- **Mica and other glass themes:** the notification menu, pop-ups and the number on the bell are readable.
- **Scores update straight away:** the colour and the "You" score (or smiley) change as soon as you change your score, without reloading.
- **Cast and staff:** the favourite stars sit inside each card, at the bottom right, instead of covering the names.
- The game **Play now** button uses the play icon instead of a filled-in rocket.
- A thin **white line** could appear down the description and cast when hovering the sidebar.
- **Seamless scrolling** frees the pictures and effects of cards far above the screen, and brings them back when you scroll up.
- **Calibre re-sync after moving a book** to another library (e.g. Fanfiction) added it again; it now updates it where you put it.
- **Favourite / owned / local-file badges** on covers sat lower than the corner when there was no score.
- The **quick status / score / progress bar** on entry pages is one slim pill, as wide as it needs (it wraps neatly only when the column is narrow).
- The **"From a file"** button in Export / Import ran past the menu.
- **Hover trailers** now use YouTube's player as YouTube requires: unmodified (its title and logo were being cropped off), clickable, and at least 200 px tall.
- The **activity calendar** on the home page no longer stretches to the edge of the screen.
- The **"You · everyone" score comparison** is now the same height as the pills next to it.
- **Faster pages:** entry pages start loading while the mouse rests on a link, long lists skip drawing rows that are off screen, and animations pause while the tab is in the background.

### For developers
- **Local file paths** (playing, subtitles, the media-file list, checking the program paths in Settings → Apps) go through one guard before anything is opened: a clean full path with no "..", rebuilt from its drive. This clears the CodeQL "uncontrolled data used in path expression" alerts.
- **Releases wait for every check:** "Build & release" now runs the whole Security workflow (CodeQL, govulncheck, gosec, vet & test) first and only builds and publishes when all of it passes. Before, a release could be published while gosec and the tests were still running.
- Every data provider now lives in its own folder under `internal/providers/` (AniList, MyAnimeList, Kitsu, MangaDex, TMDB, TVmaze, TheTVDB, Steam, VNDB, IGDB, Open Library, Google Books, MusicBrainz, iTunes and the rest) and registers itself; `internal/providers/providers.go` lists them. Helpers they share, and lookups the rating and episode code also uses, stay in `internal/meta`. The order sites are tried in is unchanged (a test checks it). Syncing and importing lists still live in `internal/APIs` and `internal/imports`.

## 1.5.0

Compared with 1.4.0. No database update is needed.

### New
- **Shut down GoTracker** from the web page (Admin → Updates, next to Restart): your library is saved and the server stops, the same as the tray's "Stop server & exit".
- **Sort by popularity**: how many people rated or track a title, using the largest count any site reports (AniList members, MyAnimeList scorers, TMDB and IMDb votes…). Titles with no count come last.
- **About & licences** (account menu): GoTracker's licence and the licence of every open-source module inside it. Releases include `THIRD_PARTY_LICENSES.txt` and `LICENSE.txt`.
- **Finish date warning:** entries that have a finish date but aren't completed (plan to watch, watching, paused or dropped) get a warning on their page with a one-click **Clear finish date**, and each library has a **Finish date, not completed** tab listing them, with a button to clear them all. Repeating keeps the date of the first time.
- **Copy link** button next to every "Where to watch & links" button. It also works when GoTracker is opened from another device over plain http.

### Fixes
- The **Images** menu on an entry page sat behind the tabs below it: it looked see-through and closed when clicked. It now opens on top.
- The **Export / Import** and **Clear library** menus (and other pop-up menus) were cut off near the edge of the window; they now always open fully inside it.
- The **quick status / score bar** on entry pages is only as wide as what's in it, and slimmer.
- **Voice actors' faces** show next to their characters for more titles: TVmaze and TheTVDB casts now keep both pictures, and anime whose characters were saved without their voice actors' photos get them from AniList the first time you open the page.

### Security
- Every request GoTracker makes is checked before it goes out: http(s) links only, no `user:password@` in links, and nothing on this computer or your network unless it's a media server you connected (this was already enforced when connecting; now it's checked up front too).

### For developers
- `THIRD_PARTY_LICENSES.txt` no longer lists version numbers, so dependency updates (Dependabot) don't make the licence check fail; the About page reads the versions from the program itself.

## 1.4.0

Compared with 1.3.0. No database update is needed.

### ⚠️ Changed
- **Data Providers** is a new page that brings together what used to be spread over three places: *Import / Export & Sync*, *Admin → Providers* and *Settings → Metadata providers*. Old links still work and lead to the right tab.
- **Metadata Manager** is now called **Metadata Scanner**.
- The **automatic sync** setting moved from Settings → Preferences to Data Providers → My sync & accounts.
- **Media servers on your network** (Plex, Jellyfin, Emby, Kodi, Audiobookshelf) can only be connected by admins, unless an admin allows everyone under Data Providers → Global metadata. Those addresses reach inside your network, so this is off by default.

### Data Providers
- **Overview** of every source: which libraries it fills, what it can do (metadata, sign-in, API key, no key needed, import, two-way sync, unofficial) and whether it's on, needs a key or is linked.
- Tabs for **My metadata** (your own sources and keys), **Global metadata** (admins: the server's keys and API clients), **My sync & accounts**, **Import data**, **Export data** and **Activity** (recent imports and syncs, with their results).
- **Sign in with Plex**: approve GoTracker on plex.tv and your token and server are filled in for you. **Sign in with AniList** works as before.
- **New metadata sources:** **MangaBaka** (manga, manhwa and manhua, no key needed) and **Trakt** (movies and TV, with the Trakt client ID: details, ratings, age ratings, trailers, and IMDb/TMDB/TVDB ids).
- **New imports:**
  - **Plex**, **Jellyfin**, **Emby** and **Kodi**: what you've watched, with play counts, last-watched dates and your ratings (and favourites from Jellyfin and Emby).
  - **Audiobookshelf**: your audiobooks with listening progress.
  - **Last.fm** and **ListenBrainz**: the albums you listened to, with a listening history per day.
- **Test buttons** for every metadata provider: check that a site answers with your keys.
- The **Sources** list on an entry names every source, including the age rating, streaming links, recommendations, score distribution, theme songs and each site's rating.
- **Scanner verbose log:** lists what each site returned and what would change.
- **Offline-ready entries:** when a title is added or refreshed, its episode list and every picture an entry shows (cast, voice actors, staff, episode thumbnails, recommendation covers) are saved, so it looks the same without internet.
- **Metadata language and region** (Settings → Preferences): TMDB titles and descriptions in your language where they exist, age ratings for your country, and Apple Music, Audible, Amazon and JustWatch for your region.
- **Automatic scans** (Data Providers → My sync & accounts): add newly installed Steam, Epic and **GOG** games and new folders from the media folders (books, music, films…) by themselves, when GoTracker starts and/or every few hours. Linked accounts can also sync at startup.
- **Playnite** can be remembered as a linked account: it re-reads your Playnite export file on every sync.
- **GOG Galaxy** games are found by the installed-games scan too.

### Import / Export
- **Export to other trackers:**
  - MyAnimeList XML (anime and manga), which also imports into AniList, Kitsu and Simkl
  - Letterboxd CSV (watched films and watchlist)
  - Goodreads CSV (also StoryGraph)
- **Installed games:** scan your Steam libraries and the Epic Games Launcher and add the games as owned, linked to their install folders. You can set where GoTracker looks.
- **Scan media folders by type:** choose Movies, TV, Music, Books… before scanning, tick what was found and add it to that library in one go, optionally looking each one up online.
- **Music from your files:** albums are named from the tags inside the files (album, artist, year, genre) and get the cover embedded in them or the folder's cover.jpg. Missing details can be looked up online and, if you tick the box, written back into the files' tags (MP3 and FLAC; existing tags are kept). The Music library has a **Scan music files** button.
- Every library page has **Export / Import**: GoTracker CSV and **Yamtrack CSV** for that library, plus MyAnimeList XML (anime, manga), Letterboxd (films) or Goodreads (books); import opens with the library already chosen.

### Entry pages
- **Seasons tab** now shows on every TV show. It used to appear only once the episode list had been loaded.
- The **Episodes** tab shows how many episodes there are.
- **Duplicate entry**: a second, independent copy of an entry for another edition or a separate run, with or without your progress and score.
- **Your score vs everyone's** is now a small chip next to your status and progress, with the longer sentence in its tooltip.
- **Edit metadata → refresh from a chosen site:** pick a provider at the top (e.g. MyAnimeList or AniList), then press ↻ next to a field such as Age rating to fill it from that site. Sites the title isn't linked to yet are matched by title and year.
- **Score distribution bars are clickable:** they open your own entries with about that score (also on the Statistics page).
- **Activity** shows the score you gave ("Scored 8"), not just "Scored".
- **More "Where to watch" searches:** Prime Video, Hulu, Disney+, Apple TV, Max, Paramount+, HIDIVE, YouTube and JustWatch; Amazon, Kindle, Audible and Goodreads for books; Steam, Epic, GOG, PlayStation, Xbox and Nintendo for games; Spotify and Apple Music for music.
- **Changing the status from the quick bar** no longer reloads the page.
- The **horizontal scrollbar** on entry pages is gone.
- **Characters & voice actors** show the voice actor's face and the character's side by side.
- **"Where to watch & links"** buttons are coloured in each service's own colour, with a short lettermark (no logos are copied).
- **Play now** on games starts them through Steam, the Epic Games Launcher, GOG Galaxy or Playnite. The **Launch game** button didn't work before (its link was blanked); it does now.
- **Steam age ratings** follow your region (PEGI, USK, ACB, CERO… before ESRB).
- **Activity** shows the time of day next to the date.
- Fixed: setting the age rating from **18+ to unknown** put 18+ straight back.

### Library
- **Hover buttons on covers:** + (one more episode), favourite and add to a list, centred on the cover. The + only shows on things you're watching, not on plan-to-watch.
- **Hover previews:** your own video file plays silently in the preview when you have one; otherwise the trailer plays, now without YouTube's title bar and logo, with the background faintly behind the title and a volume setting.
- **Sort by status:** finished first, then watching, paused, dropped and plan to watch.
- **List view columns:** Title, Score, Progress, Status, Started and Finished. The **+1 button** sits next to the progress it changes.
- The **classic list view** showed only part of each status group (it was split into pages); it now always shows everything.
- **Owned & inventory → Add**: pick something in your library to add a copy, or search for something new. The panel no longer runs off the right edge of the window.
- Titles that **aren't released yet** no longer count as missing a runtime, episode count or rating.
- The **hover buttons** (+1, favourite, add to list) now sit along the bottom of the cover.
- A **local video** in the hover preview plays with sound at your trailer volume (once you've clicked the page, as browsers require).
- **Storage** on each library page: metadata, downloaded images, image cache and local files.
- **Clear library** on each library page, after typing its name; a backup is made first.
- **Owned & Inventory** has tabs per library, the inventory folds away (remembered), and **Add as separate copies** adds e.g. five Blu-rays from one template at once.
- The price of a new copy uses **your currency** (Settings → Preferences) instead of the last one used.

### New pages
- **Calendar**: a month of episode air dates and releases for everything you track (paused and dropped titles are left out), with an agenda below and a filter by library.
- **Tags & genres**: every genre and tag in your library with how many entries have it, a search box, and the entries for the one you pick.
- **Find a setting**: a search box on Settings, Data Providers and Admin. Type "trailer" and it tells you *User › Settings › Appearance › Accessibility & motion*, with a link straight there.
- **Errors** (admins, in the sidebar under Tools): failed pages, metadata sites that didn't answer, sync problems and crashes, with a red count that pulses gently when something new happens.
- **Music player**: play the albums in your Music library that have files on this computer: album list, queue, shuffle and repeat, a waveform of the track you can click to seek, a live visualiser, the album art behind it, keyboard shortcuts and your keyboard's media keys. Albums have a **Play in music player** button.
- **Upcoming** looks as far ahead as you choose (7 days to a year, remembered) and includes episodes and releases.
- **History** shows each title's cover next to its entry, and the full date and time.

### Statistics & badges
- **184 badges in 26 groups:** perfect scores, reviews, favourites, genres and decades explored, classics, marathons, plans, active days, lists and more. *All badges* shows every one, locked ones included, with what they need.
- **Status breakdown:** what share of your library is completed, planned, watching, paused or dropped (click one to open those entries).

### Settings
- **Date format** (May 24, 2026 · 24 May 2026 · 2026-05-24 · 24/05/2026 · 05/24/2026 · 24.05.2026) and a **24-hour clock**.
- **Delete a library**: remove every entry of one type (e.g. all TV shows) after typing its name to confirm. A database backup is made first.
- **Sound effects (optional):** finishing something, scoring, opening a title and the sidebar, with a volume slider.
- **Automatic cleanup** (Admin → Images): once a day, what deleted entries leave behind is removed: titles no one tracks any more, their episode lists, downloaded covers, photos of removed copies and cached pictures nothing uses. "See what would be removed" shows it first. Files saved in the last two days are always kept.

### Security & data safety
- **Private vault:** notes, reviews, tags, copy details and account tokens saved while your vault was locked (by an import or a background sync) were stored unencrypted. They are now encrypted as soon as the vault is unlocked, and automatic syncs and scans wait until it is unlocked.
- **API keys no longer appear in error messages.** Some sites take the key in the link (TMDB, Google Books, Comic Vine, Giant Bomb, Steam, Last.fm); when a request failed, the full link could show up in job logs, sync results and the Errors page, where users other than the admin could see the server's keys.
- **Plex sign-in** only completes for the user who started it.
- Writing tags into music files leaves alone the parts of a tag it can't rewrite safely (and whole ID3v2.2 tags) instead of risking a damaged field.
- The **automatic cleanup** never touches titles written in the last hour (an import still creating its entries), files saved in the last two days, or files it doesn't recognise as images. Deletions stay inside GoTracker's own folders even if a folder inside them is replaced by a link.

### For developers
- Data providers can live in their own folder, `internal/providers/<name>/`, and register themselves; MangaBaka and Trakt are the first. Each one describes what it can do (sign-in, API key, no key, import) and which libraries it serves, which is what the Data Providers overview shows. `internal/providers/providers.go` explains how to add one.
- The tests moved to `test/<package>/`; run them with `go test ./test/...`. The GitHub workflows run them from there.
