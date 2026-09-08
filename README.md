# Clipper: cross-platform clipboard library

[![Go Reference](https://pkg.go.dev/badge/github.com/zyedidia/clipper.svg)](https://pkg.go.dev/github.com/zyedidia/clipper)
[![MIT License](https://img.shields.io/badge/license-MIT-blue.svg)](https://github.com/zyedidia/clipper/blob/master/LICENSE)

Platforms supported:

* Linux (via `xclip` or `xsel` or `wl-copy`/`wl-paste`)
* MacOS (via `pbcopy`/`pbpaste`)
* Windows (via the Windows clipboard API)
* WSL (via `clip.exe`/`powershell.exe`)
* Android Termux (via `termux-clipboard-set`/`termux-clipboard-get`)
* Plan9 (via `/dev/snarf`)
* Anything else (via a user-defined script)

Fallback methods:

* Internal in-memory clipboard
* File-based clipboard

# Example

```
func main() {
    clip, err := clipper.GetClipboard(clipper.Clipboards...)
    must(err)

    // copy from stdin
    data, err := io.ReadAll(os.Stdin)
    must(err)
    err = clip.WriteAll(clipper.RegClipboard, data)
    must(err)

    // paste to stdout
    data, err := clip.ReadAll(clipper.RegClipboard)
    must(err)
    fmt.Print(string(data))
}
```

A CLI tool is provided as an example in `cmd/clipper`.

## Background detection

Applications can start clipboard detection while displaying their interface:

```go
clip := clipper.GetClipboardAsync(clipper.Clipboards...)

// Display the interface before using the clipboard.

data, err := clip.ReadAll(clipper.RegClipboard)
```

Detection tries candidates in the supplied order and stops at the first usable
backend. `Init`, `ReadAll`, and `WriteAll` wait if detection is still running and
return the detection error if no backend works. Calling `Init` again waits for
the same result. Create a new selection to detect newly installed tools, after
the previous selection has finished using its candidate objects.

The first clipboard operation can still wait for slow command searches or
backend probes. To include an in-memory fallback, append an `Internal` clipboard
to the candidates, as with `GetClipboard`. The returned clipboard does not add
synchronization around the selected backend's reads or writes.
