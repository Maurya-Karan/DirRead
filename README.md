# dirread (`dls`)

A visual `ls` for the terminal.

`dirread` spawns a fast, ephemeral native window directly from your shell to inspect one or multiple directories side-by-side. No background daemon, no Electron, no config files—just run `dls`, scan or grab what you need, hit `Esc`, and land right back in your terminal.

![dirread demo](./assets/demo.gif)

## Why?

Terminal file listing usually forces a tradeoff: flat walls of text (`ls`, `eza`) or full-blown modal file managers (`yazi`, `lf`, `broot`) with their own keybindings and learning curves.

`dirread` sits in the middle:

- **Zero daemon:** Spawns on demand and exits completely when closed.
- **Multi-folder view:** Inspect multiple paths side-by-side in a single window (`dls ./src ./tests ./docs`).
- **Mouse + keyboard:** Click to dive into folders or copy paths, or stay on the keyboard with type-ahead jump and arrow navigation.
- **Native & lightweight:** Single compiled Go binary using Gio UI with concurrent directory scanning.
- **Cross-platform:** Works on Windows, Linux, and macOS.

## Usage

```bash
# Inspect the current directory
dls

# Inspect a specific directory
dls ./src

# Inspect multiple directories side-by-side
dls ./cmd ./internal ./pkg

```

Both `dirread` and the shorter `dls` alias invoke the same binary.


## Installation

### Windows (PowerShell)

Installs to `%LOCALAPPDATA%\Programs\dirread`, adds it to your User `PATH`, and links the `dls` alias:

```powershell
irm [https://raw.githubusercontent.com/](https://raw.githubusercontent.com/)Maurya-Karan/DirRead/main/scripts/install.ps1 | iex

```

### Linux / macOS

Installs to `/usr/local/bin` (falling back to `~/.local/bin`) and symlinks `dls`:

```bash
curl -fsSL [https://raw.githubusercontent.com/](https://raw.githubusercontent.com/)Maurya-Karan/DirRead/main/scripts/install.sh | sh

```

### Build from Source

Requires Go 1.22+ (and standard Gio UI system dependencies on Linux):

```bash
git clone [https://github.com/](https://github.com/)Maurya-Karan/DirRead.git
cd dirread
go build -o dirread .

```

## Uninstalling

**Windows:**

```powershell
irm [https://raw.githubusercontent.com/](https://raw.githubusercontent.com/)Maurya-Karan/DirRead/main/scripts/uninstall.ps1 | iex

```

**Linux / macOS:**

```bash
curl -fsSL [https://raw.githubusercontent.com/](https://raw.githubusercontent.com/)Maurya-Karan/DirRead/main/scripts/uninstall.sh | sh

```

## Controls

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



## License

Licensed under the [GNU General Public License v3.0](https://www.google.com/search?q=LICENSE) (`GPL-3.0-only`).

```
