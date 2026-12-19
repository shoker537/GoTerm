# GoTerm

GoTerm is a tabbed terminal and SSH client for Windows, written in Go with Gio. It brings local shells and remote SSH sessions into one window. The interface is in Russian.


### Warning
This project uses [GoGo SDK](https://github.com/shoker537/GoGo)

## Running from sources

To run GoTerm from source, install Go 1.27.3 and GoGo SDK and run this from the repository root in PowerShell:

```powershell
go run .
```

The project uses the copy of Gio included in `third_party/gioui`.

## Using GoTerm

- **Local shells.** Open Windows PowerShell or Command Prompt in a tab. PowerShell 7 appears when GoTerm detects it.
- **SSH.** Choose **Быстрое подключение** (Quick Connect) and enter `user@host:port`, or choose **Новый хост** (New Host) to save a reusable profile. Profiles support password or private-key authentication and can be organized into groups.
- **XShell import.** Choose **Импорт XShell** to import detected sessions and any saved passwords GoTerm can recover.
- **Terminal settings.** Adjust the font, cursor, scrollback limit, and copy-on-select behavior in Settings.
- **AI chat.** The optional side panel supports Claude, ChatGPT, and Clawd. Depending on the provider, the assistant can use terminal output as context and suggest commands.

GoTerm stores profiles and settings under `%APPDATA%\GoTerm`.

## Source layout

| Path | Purpose |
| --- | --- |
| `main.go` | Starts the desktop app |
| `internal/ui` | Windows, tabs, settings, and terminal rendering |
| `internal/term` | Terminal emulation, escape sequences, and scrollback |
| `internal/sess` | Local shell and SSH sessions |
| `internal/store` | Saved profiles, settings, and XShell import |
| `internal/ai` | AI provider integrations |
