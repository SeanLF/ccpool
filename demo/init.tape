# VHS tape -> demo/init.png (a static screenshot). Regenerate: `make demo` (or `vhs demo/init.tape` from repo root).
# `ccpool init` is dry-run by default: it prints exactly what it would wire, and writes nothing.
Output demo/_init.gif

Set Shell "bash"
Set FontSize 16
Set Width 1500
Set Height 560
Set Padding 24
Set Theme "Catppuccin Mocha"
Set WaitTimeout 30s

Hide
Type "source demo/setup.sh && clear" Enter
Sleep 800ms
Show

Type "# one command wires ccpool into Claude Code -- dry-run by default:" Enter
Sleep 900ms
Type "ccpool init" Enter
Wait
Sleep 500ms
Screenshot demo/init.png
