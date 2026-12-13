# Started working on cli dirread

Mkfifo is showing error, maybe mkfifo doesn't exist, or doesn't work on windows.

i checked pipe doesn't work the same way as linux, slightly different.

For now, i want faster deployment so shfting to sockets. as they are similar in each os.

Tested sockets successfully.

communication can work, but installations differ from each other and since i'll be using package managers, first i'll work with cli only.

Reading Directories from cli.

removed goroutines as it works with command and doesn't need to exist in the background.

added middle click to go back

now we can go forward and backward in sections.
left click: copy path
middle click: back (folder)
right click: go inside folder

However the boundaries of layout is set when it is launched, so it doesn't change with increased content.

cleaned directory,

Major overhaul: added keys and mouse shortcuts and colors.

minor optimizations and removed unnecessary burden of os.DirEntry.

| Action | Mouse | Keyboard | Behavior |
| --- | --- | --- | --- |
| **Navigate tiles** | Move cursor / Scroll wheel | `↑` `↓` `←` `→` | Moves across the 2D grid and auto-scrolls; `↑` from row 0 selects the section header pill. |
| **Jump to start / end** | — | `Home` / `End` | Selects the first or last item in the active section. |
| **Switch section / cycle** | Move cursor onto another card | `Tab` / `Shift + Tab` | Switches section cards in multi-folder mode; steps through tiles in single-folder mode. |
| **Type-Ahead jump** | — | Type any characters | Jumps to the first matching entry (resets after 800ms; repeat a single letter to cycle matches). |
| **Enter folder (in-overlay)** | Left-click folder **upper 60%** (icon) | `Enter` on folder | Opens the subfolder inside the current section card. |
| **Copy full path** | Left-click folder **lower 40%** (name), **file tile**, or **header pill** | `Ctrl + C` (`Cmd + C` on macOS) or `Enter` on file / header | Copies the full path (`Ctrl + C` with nothing selected copies the active section's root path). |
| **Copy bare name only** | `Shift + Left-Click` any tile or header pill | `Ctrl + Shift + C` (`Cmd + Shift + C` on macOS) | Copies only the filename or folder name without its parent path. |
| **Open externally in OS** | Right-click any tile or header pill | `Shift + Enter` | Launches the file in its default app or opens the folder in Explorer / Finder / file manager. |
| **Go to parent folder** | Middle-click or Mouse Back (`Btn 4`) on card | `Backspace` | Navigates the active section up one level; keyboard mode restores selection to the exited folder. |
| **Go forward in history** | Mouse Forward (`Btn 5`) on card | `Shift + Backspace` | Steps forward through folders recently exited via Back. |
| **Clear search / Close** | Click outside window | `Esc` | First `Esc` clears an active Type-Ahead query; otherwise closes the overlay immediately. |


* **Color cues:** Neutral slate highlights folder traversal, **Ice Blue** marks copy targets (folder lower 40% band, file tiles, header path pill), **Mint Green** confirms clipboard copies, and **Violet / Coral** indicate Type-Ahead match or miss.