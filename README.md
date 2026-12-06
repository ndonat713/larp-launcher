# LARP Launcher (Windows)

Egyetlen exe, külső függőség nélkül (Go + Win32/GDI). Tedd bárhova, indítsd el:

1. Első indításkor letölti a GitHub releases-ből a Windows FULL csomagot, és az exe mellé kibontja a `Larp` mappát.
2. Következő indításoknál összeveti a `Larp/BUILD.txt` verzióját a legfrissebb stabil release-szel; ha van újabb, csak az UPDATE csomagot tölti le és felülírja a `Larp` mappát.
3. Ha nincs `Larp/game-dir.txt`, létrehozza, és megnyitja a játékmappa-tallózót.
4. SETTINGS fül: SERIES X / SERIES S, Skip intro jelölőnégyzet (ki: `-Intro` kapcsoló), GAME FOLDER, CHECK FOR UPDATES (az exe melletti `launcher-settings.txt`-ben megjegyzi), PLAY: ugyanazt futtatja, mint a series-x.cmd / series-s.cmd:
   `powershell -NoProfile -ExecutionPolicy Bypass -File Larp\bin\launch.ps1 [-SeriesS]`

## Opcionális `launcher.json` (az exe mellett)
Ha a release asset-nevek nem az automatikus felismerés szerintiek:
```json
{ "repo": "gamingwithhomie/larp", "fullAsset": "windows.*full\\.zip$", "updateAsset": "update.*\\.zip$" }
```

## Fordítás
```
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H=windowsgui -s -w" -o LarpLauncher.exe .
go test ./...    # logika tesztek (Linux/Windows)
```
