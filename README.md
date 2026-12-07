# LARP Launcher

<p align="center">
  <img src="assets/home.png" width="80%">
  <img src="assets/settings.png" width="40%">
  <img src="assets/launcher-settings.png" width="40%">
</p>

---

**[English](#english) | [Magyar](#magyar)**

---

## English

A small Windows launcher for [LARP](https://github.com/larpcity/larp) with a Rockstar-Launcher-style dark UI and a GTA VI inspired look. It is a single `.exe` with no dependencies, written in Go with plain Win32/GDI.

### What it does

- **First start:** downloads the Windows **FULL** package from the GitHub releases and extracts the `Larp` folder next to the launcher exe.
- **NVIDIA / AMD:** the launcher detects your GPU vendor and installs / updates the matching package (see *GPU variants* below).
- **Updates:** on every start it compares the version in `Larp/BUILD.txt` with the newest stable release. If there is a newer one, it downloads only the **UPDATE** package and overwrites the `Larp` folder. Updates are applied **version by version** (e.g. 1.1.9 → 1.1.10 → 1.1.11 → latest), not straight to the newest one. If a version has no UPDATE package (only FULL), the launcher asks whether to use the FULL package or stop updating at that version.
- **Game folder:** if `Larp/game-dir.txt` is missing (or empty / points to a folder that no longer exists), it creates the file and asks you to browse for the game folder. This file is never overwritten by updates.
- **Play:** launches the game with the selected options (see below).
- Downloads are checked (size and SHA-256 when GitHub provides it) and archives are extracted safely.
- If GitHub is not reachable but LARP is already installed, you can still play offline.

### Tabs

| Tab | Contents |
| --- | --- |
| **HOME** | Status, download progress, **PLAY** button |
| **SETTINGS** | **Series X / Series S**, **GPU** (Auto / NVIDIA / AMD), **Skip intro**, **Debug**, **Game folder**, **Check for updates** |
| **LAUNCHER** | Launcher version, launcher self-update from GitHub, **language** (English / Magyar / Deutsch / Polski) |

### GPU variants (NVIDIA / AMD)

Releases can contain packages for both vendors:

| GPU | FULL package | UPDATE package |
| --- | --- | --- |
| NVIDIA | `larp-v1.2.1-windows-FULL.zip` or `larp-v1.2.1-windows-nvidia-FULL.zip` | `larp-v1.2.1-windows-UPDATE.zip` or `...-windows-nvidia-UPDATE.zip` |
| AMD | `larp-v1.2.1-windows-amd-FULL.zip` | `larp-v1.2.1-windows-amd-UPDATE.zip` |

- The vendor is detected from the installed display adapters (**Auto**). If both are present (e.g. a laptop with an AMD iGPU and an NVIDIA GPU), NVIDIA is used. You can override it in **SETTINGS → GPU**.
- Not every release has an AMD build. For AMD, only releases that contain an AMD package are used, so version-by-version updates skip the others.
- **First start:** the detected GPU vendor is used right away (no question asked). You can change it later in **SETTINGS → GPU**.
- **Switching builds:** if you pick the other vendor in **SETTINGS → GPU**, the launcher installs that vendor's FULL package right away, even if its newest build is older than the version you have now. In **Auto** mode, if the installed build belongs to the other vendor than the detected one, it asks first.

### How launching works

On **PLAY** the launcher reads the current `Larp/series-x.cmd` or `Larp/series-s.cmd` (depending on the selected edition) and adjusts it before running:

- **Skip intro off** → `-Intro` is added to the `launch.ps1` command (before `%*`).
- **Skip intro on** → the command is left as it is.
- **Debug off** → `pause` is removed and no console window is shown.
- **Debug on** → `pause` stays and the console remains visible.

Because the `.cmd` file is read on every start, changes to it are picked up automatically. If the file is missing, the equivalent built-in command is used:
`powershell -NoProfile -ExecutionPolicy Bypass -File "Larp\bin\launch.ps1" [-SeriesS] [-Intro]`

### Language

The launcher UI is available in **English** (default on a fresh start), **Magyar**, **Deutsch** and **Polski**. Switch it on the LAUNCHER tab; the choice is saved in `launcher-settings.txt` (`lang=en|hu|de|pl`).

For developers: all texts live in `i18n.go` (`table`). **Every new text must be added in all four languages**; `go test ./...` fails if a language is missing or the format verbs (`%s`, `%d`) differ.

### Files created next to the exe

| File / folder | Purpose |
| --- | --- |
| `Larp/` | The installed game package |
| `Larp/game-dir.txt` | Path of the game folder (UTF-8, no trailing newline) |
| `launcher-settings.txt` | Edition, GPU, skip intro, debug, language |
| `launcher.json` *(optional, you create it)* | Overrides, see below |

### Optional `launcher.json`

```json
{
  "repo": "larpcity/larp",
  "fullAsset": "windows.*FULL\\.zip$",
  "updateAsset": "windows.*UPDATE\\.zip$",
  "fullAssetAmd": "windows-amd.*FULL\\.zip$",
  "updateAssetAmd": "windows-amd.*UPDATE\\.zip$",
  "launcherRepo": "ndonat713/larp-launcher"
}
```

- `repo`: GitHub repo with the game releases (default: `larpcity/larp`; if it cannot be read, the old name `gamingwithhomie/larp` is tried as a fallback).
- `fullAsset` / `updateAsset`: regular expressions for the asset names. By default `*FULL.zip` and `*UPDATE.zip` style names are detected automatically; AMD and Linux packages are ignored.
- `fullAssetAmd` / `updateAssetAmd`: the same for the AMD variant.
- `launcherRepo`: GitHub repo with launcher releases, used by the LAUNCHER tab (default: `ndonat713/larp-launcher`). The release needs an `.exe` or `.zip` asset with `launcher` in its name, and a tag like `v1.1.2`.

Only stable releases with tags like `v1.1.11` are considered (pre-releases and date-style tags are skipped).

### Build

Requires [Go](https://go.dev/dl/) 1.24 or newer.

```powershell
$env:GOOS="windows"; $env:GOARCH="amd64"
go build -trimpath -ldflags "-H=windowsgui -s -w -X main.launcherVersion=1.1.1" -o LarpLauncher.exe .
go test ./...
```

Source layout: `i18n.go` (all UI texts, 4 languages), `logic.go` (releases, download, extraction, cmd handling, self-update), `main_windows.go` (window, drawing, input, launching), `logic_test.go` (tests).

### Notes

- The exe is not code-signed, so Windows SmartScreen may warn on first run ("More info" → "Run anyway").
- Windows x64 only.

---

## Magyar

Egy kis Windows indító a [LARP](https://github.com/larpcity/larp)-hoz, Rockstar Launcher stílusú sötét felülettel és GTA VI hangulatú megjelenéssel. Egyetlen `.exe`, külső függőség nélkül, Go nyelven, sima Win32/GDI-vel írva.

### Mit csinál

- **Első indítás:** letölti a GitHub releases-ből a Windows **FULL** csomagot, és az exe mellé kibontja a `Larp` mappát.
- **NVIDIA / AMD:** felismeri a videókártya gyártóját, és a hozzá tartozó csomagot telepíti / frissíti (lásd lent: *Videókártya-változatok*).
- **Frissítés:** minden indításkor összeveti a `Larp/BUILD.txt` verzióját a legfrissebb stabil release-szel. Ha van újabb, csak az **UPDATE** csomagot tölti le, és felülírja a `Larp` mappát. A frissítés **verziónként egyesével** történik (pl. 1.1.9 → 1.1.10 → 1.1.11 → legfrissebb), nem ugrik egyből a legújabbra. Ha egy verziónál nincs UPDATE csomag (csak FULL), megkérdezi, hogy használja-e a FULL-t, vagy álljon meg azon a verzión.
- **Játékmappa:** ha nincs `Larp/game-dir.txt` (vagy üres, illetve már nem létező mappára mutat), létrehozza a fájlt, és megkéri, hogy tallózd be a játék mappáját. Ezt a fájlt a frissítés soha nem írja felül.
- **Play:** a kiválasztott beállításokkal elindítja a játékot (lásd lent).
- A letöltést ellenőrzi (méret, és SHA-256, ha a GitHub megadja), a kicsomagolás biztonságos.
- Ha a GitHub nem érhető el, de a LARP már telepítve van, offline is lehet játszani.

### Fülek

| Fül | Tartalom |
| --- | --- |
| **HOME** | Állapot, letöltési haladás, **PLAY** gomb |
| **SETTINGS** | **Series X / Series S**, **GPU** (Auto / NVIDIA / AMD), **Skip intro**, **Debug**, **Game folder**, **Check for updates** |
| **LAUNCHER** | A launcher verziója, önfrissítés GitHubról, **nyelv** (English / Magyar / Deutsch / Polski) |

### Videókártya-változatok (NVIDIA / AMD)

A release-ek mindkét gyártóhoz tartalmazhatnak csomagot:

| Videókártya | FULL csomag | UPDATE csomag |
| --- | --- | --- |
| NVIDIA | `larp-v1.2.1-windows-FULL.zip` vagy `larp-v1.2.1-windows-nvidia-FULL.zip` | `larp-v1.2.1-windows-UPDATE.zip` vagy `...-windows-nvidia-UPDATE.zip` |
| AMD | `larp-v1.2.1-windows-amd-FULL.zip` | `larp-v1.2.1-windows-amd-UPDATE.zip` |

- A gyártót a telepített videókártyákból ismeri fel (**Auto**). Ha mindkettő jelen van (pl. AMD integrált és NVIDIA kártya a laptopban), az NVIDIA-t használja. A **SETTINGS → GPU** résznél kézzel is felülbírálható.
- Nem minden release-nek van AMD változata. AMD-nél csak az AMD csomagot tartalmazó release-eket használja, ezért a verziónkénti frissítés a többit kihagyja.
- **Első indítás:** egyből az észlelt videókártya-gyártót használja (nem kérdez rá). Később a **SETTINGS → GPU** résznél módosítható.
- **Váltás a buildek között:** ha a **SETTINGS → GPU** résznél a másik gyártót választod, azonnal telepíti annak a gyártónak a FULL csomagját, akkor is, ha annak legújabb buildje régebbi, mint a jelenlegi verzió. **Auto** módban, ha a telepített build a másik gyártóhoz tartozik, mint az észlelt, előbb megkérdezi.

### Hogyan indul a játék

A **PLAY** kiolvassa az aktuális `Larp/series-x.cmd` vagy `Larp/series-s.cmd` fájlt (a kiválasztott kiadástól függően), és futtatás előtt módosítja:

- **Skip intro ki** → a `launch.ps1` parancshoz bekerül a `-Intro` (a `%*` elé).
- **Skip intro be** → a parancs változatlan.
- **Debug ki** → a `pause` kimarad, és nincs konzolablak.
- **Debug be** → a `pause` marad, a konzolablak látszik.

Mivel a `.cmd` fájlt minden indításkor újra beolvassa, a módosításait automatikusan átveszi. Ha a fájl hiányzik, a beépített, azonos parancsot használja:
`powershell -NoProfile -ExecutionPolicy Bypass -File "Larp\bin\launch.ps1" [-SeriesS] [-Intro]`

### Nyelv

A felület **English** (friss indításkor ez az alapértelmezett), **Magyar**, **Deutsch** és **Polski** nyelven érhető el. A LAUNCHER fülön lehet váltani; a választás a `launcher-settings.txt`-be kerül (`lang=en|hu|de|pl`).

Fejlesztőknek: minden szöveg az `i18n.go`-ban van (`table`). **Minden új szöveget mind a négy nyelven meg kell írni**; a `go test ./...` hibát jelez, ha egy nyelv hiányzik, vagy eltér a formátumjelölők (`%s`, `%d`) száma.

### Az exe mellett létrejövő fájlok

| Fájl / mappa | Mire való |
| --- | --- |
| `Larp/` | A telepített játékcsomag |
| `Larp/game-dir.txt` | A játékmappa elérési útja (UTF-8, záró sortörés nélkül) |
| `launcher-settings.txt` | Kiadás, videókártya, skip intro, debug, nyelv |
| `launcher.json` *(opcionális, te hozod létre)* | Felülbírálások, lásd lent |

### Opcionális `launcher.json`

```json
{
  "repo": "larpcity/larp",
  "fullAsset": "windows.*FULL\\.zip$",
  "updateAsset": "windows.*UPDATE\\.zip$",
  "fullAssetAmd": "windows-amd.*FULL\\.zip$",
  "updateAssetAmd": "windows-amd.*UPDATE\\.zip$",
  "launcherRepo": "ndonat713/larp-launcher"
}
```

- `repo`: a játék release-eit tartalmazó GitHub repó (alapértelmezés: `larpcity/larp`; ha nem olvasható, tartalékként a régi `gamingwithhomie/larp` nevet próbálja).
- `fullAsset` / `updateAsset`: reguláris kifejezések az asset-nevekhez. Alapból a `*FULL.zip` és `*UPDATE.zip` típusú neveket magától felismeri, az AMD és Linux csomagokat kihagyja.
- `fullAssetAmd` / `updateAssetAmd`: ugyanez az AMD változathoz.
- `launcherRepo`: a launcher kiadásait tartalmazó GitHub repó, a LAUNCHER fül használja (alapértelmezés: `ndonat713/larp-launcher`). A release-ben kell egy `.exe` vagy `.zip` asset, amelynek a nevében szerepel a `launcher`, a tag pedig például `v1.1.2`.

Csak a `v1.1.11` formátumú tagekkel ellátott stabil release-eket veszi figyelembe (az előzetes és a dátum jellegű tageket kihagyja).

### Fordítás

[Go](https://go.dev/dl/) 1.24 vagy újabb kell hozzá.

```powershell
$env:GOOS="windows"; $env:GOARCH="amd64"
go build -trimpath -ldflags "-H=windowsgui -s -w -X main.launcherVersion=1.1.1" -o LarpLauncher.exe .
go test ./...
```

Forrás felépítése: `i18n.go` (minden felületi szöveg, 4 nyelven), `logic.go` (release-ek, letöltés, kicsomagolás, cmd kezelés, önfrissítés), `main_windows.go` (ablak, rajzolás, bemenet, indítás), `logic_test.go` (tesztek).

### Megjegyzések

- Az exe nincs kódaláírással ellátva, ezért a Windows SmartScreen figyelmeztethet az első indításkor ("További információ" → "Futtatás mindenképp").
- Csak Windows x64.
