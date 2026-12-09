package main

// Launcher UI languages: English (default), Hungarian, German, Polish.
//
// RULE: every user-visible text must be added to `table` in ALL four languages
// (the test in i18n_test.go fails when a language is missing or when the
// format verbs (%s, %d) differ between languages).

import (
	"errors"
	"fmt"
	"sync/atomic"
)

type language struct{ Code, Name string }

// Order matters: it is the index into the [4]string rows of `table`.
var langs = []language{{"en", "English"}, {"hu", "Magyar"}, {"de", "Deutsch"}, {"pl", "Polski"}}

var curLang atomic.Value // string

func init() { curLang.Store("en") }

func langIndex(code string) int {
	for i, l := range langs {
		if l.Code == code {
			return i
		}
	}
	return 0
}

// setLang selects the UI language; unknown codes fall back to English.
func setLang(code string) { curLang.Store(langs[langIndex(code)].Code) }

func getLang() string { return curLang.Load().(string) }

// T translates key into lang (fmt.Sprintf is applied when args are given).
func T(lang, key string, args ...any) string {
	row, ok := table[key]
	if !ok {
		return key
	}
	s := row[langIndex(lang)]
	if s == "" {
		s = row[0]
	}
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}

// tr translates into the currently selected language.
func tr(key string, args ...any) string { return T(getLang(), key, args...) }

// keyedErr is an error whose text can be shown in any language.
type keyedErr struct {
	key  string
	args []any
}

func (e *keyedErr) Error() string { return T("en", e.key, e.args...) }

func kerr(key string, args ...any) error { return &keyedErr{key, args} }

// errText renders an error in the current language (plain errors are shown as they are).
func errText(err error) string {
	var k *keyedErr
	if errors.As(err, &k) {
		return tr(k.key, k.args...)
	}
	return err.Error()
}

// English | Magyar | Deutsch | Polski
var table = map[string][4]string{
	// ---- hero / tabs
	"tagline":      {"WELCOME TO VICE CITY", "ÜDVÖZÖLJÜK VICE CITYBEN", "WILLKOMMEN IN VICE CITY", "WITAJ W VICE CITY"},
	"tab_home":     {"HOME", "FŐOLDAL", "START", "START"},
	"tab_settings": {"SETTINGS", "BEÁLLÍTÁSOK", "EINSTELLUNGEN", "USTAWIENIA"},
	"tab_launcher": {"LAUNCHER", "LAUNCHER", "LAUNCHER", "LAUNCHER"},

	// ---- home tab
	"btn_play":          {"PLAY", "INDÍTÁS", "SPIELEN", "GRAJ"},
	"btn_running":       {"RUNNING", "FUT", "LÄUFT", "DZIAŁA"},
	"btn_wait":          {"PLEASE WAIT", "VÁRJ", "BITTE WARTEN", "CZEKAJ"},
	"btn_retry":         {"RETRY", "ÚJRA", "WIEDERHOLEN", "PONÓW"},
	"game_folder":       {"Game folder: %s", "Játékmappa: %s", "Spielordner: %s", "Folder gry: %s"},
	"game_folder_unset": {"Game folder: not set", "Játékmappa: nincs beállítva", "Spielordner: nicht festgelegt", "Folder gry: nie ustawiono"},
	"shader_impact":     {"Shader cache impact: %s", "Shader-gyorsítótár hatása: %s", "Auswirkung auf den Shader-Cache: %s", "Wpływ na pamięć podręczną shaderów: %s"},
	"not_installed":     {"LARP is not installed yet", "A LARP még nincs telepítve", "LARP ist noch nicht installiert", "LARP nie jest jeszcze zainstalowany"},

	// ---- settings tab
	"lbl_edition":       {"EDITION", "KIADÁS", "EDITION", "EDYCJA"},
	"lbl_launch_opts":   {"LAUNCH OPTIONS", "INDÍTÁSI BEÁLLÍTÁSOK", "STARTOPTIONEN", "OPCJE URUCHAMIANIA"},
	"lbl_tools":         {"TOOLS", "ESZKÖZÖK", "WERKZEUGE", "NARZĘDZIA"},
	"chk_skip_intro":    {"Skip intro", "Intro kihagyása", "Intro überspringen", "Pomiń intro"},
	"chk_debug":         {"Debug", "Debug", "Debug", "Debug"},
	"btn_game_folder":   {"GAME FOLDER", "JÁTÉKMAPPA", "SPIELORDNER", "FOLDER GRY"},
	"btn_check_updates": {"CHECK FOR UPDATES", "FRISSÍTÉSEK KERESÉSE", "NACH UPDATES SUCHEN", "SPRAWDŹ AKTUALIZACJE"},

	"lbl_gpu":        {"GPU (detected: %s)", "VIDEÓKÁRTYA (észlelt: %s)", "GPU (erkannt: %s)", "GPU (wykryto: %s)"},
	"gpu_unknown":    {"unknown", "ismeretlen", "unbekannt", "nieznany"},
	"gpu_auto":       {"AUTO", "AUTO", "AUTO", "AUTO"},
	"st_variant_sub": {"The selected GPU variant differs from the installed build.", "A kiválasztott videókártya-változat eltér a telepített buildtől.", "Die gewählte GPU-Variante weicht vom installierten Build ab.", "Wybrany wariant GPU różni się od zainstalowanej wersji."},
	"dlg_gpu_manual": {
		"You changed the GPU setting to %s.\n\nThis downloads and installs the %s FULL package and replaces the installed %s build.\n\nInstall it now?",
		"A videókártya-beállítást erre módosítottad: %s.\n\nEz letölti és telepíti a(z) %s FULL csomagot, és lecseréli a telepített %s buildet.\n\nTelepítsem most?",
		"Du hast die GPU-Einstellung auf %s geändert.\n\nDadurch wird das %s-FULL-Paket heruntergeladen und installiert und der installierte %s-Build ersetzt.\n\nJetzt installieren?",
		"Zmieniono ustawienie GPU na %s.\n\nSpowoduje to pobranie i instalację pakietu %s FULL oraz zastąpienie zainstalowanej wersji %s.\n\nZainstalować teraz?",
	},

	// ---- add-ons tab (Streamline / MFG Unlocker)
	"tab_addons":          {"ADD-ONS", "KIEGÉSZÍTŐK", "ZUSÄTZE", "DODATKI"},
	"lbl_addons":          {"OPTIONAL COMPONENTS", "OPCIONÁLIS KOMPONENSEK", "OPTIONALE KOMPONENTEN", "OPCJONALNE KOMPONENTY"},
	"comp_installed":      {"Installed: %s", "Telepítve: %s", "Installiert: %s", "Zainstalowano: %s"},
	"comp_not_inst":       {"Not installed", "Nincs telepítve", "Nicht installiert", "Nie zainstalowano"},
	"comp_note":           {"MFG Unlocker needs NVIDIA Streamline, so it is installed together with it. Updates are checked on every start.", "Az MFG Unlockerhez kell az NVIDIA Streamline, ezért azzal együtt települ. A frissítéseket minden indításkor ellenőrzi.", "MFG Unlocker benötigt NVIDIA Streamline und wird deshalb damit zusammen installiert. Updates werden bei jedem Start geprüft.", "MFG Unlocker wymaga NVIDIA Streamline, dlatego instaluje się razem z nim. Aktualizacje są sprawdzane przy każdym uruchomieniu."},
	"comp_note2":          {"Unchecking an add-on removes its files from Larp/bin.", "Egy kiegészítő kipipálásának megszüntetése törli a fájljait a Larp/bin mappából.", "Das Abwählen eines Zusatzes löscht seine Dateien aus Larp/bin.", "Odznaczenie dodatku usuwa jego pliki z Larp/bin."},
	"comp_installing":     {"Installing %s %s", "%s %s telepítése", "%s %s wird installiert", "Instalowanie %s %s"},
	"comp_checking":       {"Checking %s…", "%s ellenőrzése…", "%s wird geprüft…", "Sprawdzanie %s…"},
	"comp_extracting":     {"Copying files…", "Fájlok másolása…", "Dateien werden kopiert…", "Kopiowanie plików…"},
	"dl_simple":           {"%s / %s  (%d%%)", "%s / %s  (%d%%)", "%s / %s  (%d%%)", "%s / %s  (%d%%)"},
	"dl_simple_nototal":   {"%s downloaded", "%s letöltve", "%s heruntergeladen", "Pobrano %s"},
	"note_comp_done":      {"Add-ons updated: %s", "Kiegészítők frissítve: %s", "Zusätze aktualisiert: %s", "Dodatki zaktualizowane: %s"},
	"note_comp_failed":    {"%s failed: %s", "%s sikertelen: %s", "%s fehlgeschlagen: %s", "%s nie powiodło się: %s"},
	"note_comp_remove":    {"Could not remove %s: %s", "%s eltávolítása sikertelen: %s", "%s konnte nicht entfernt werden: %s", "Nie udało się usunąć %s: %s"},
	"err_comp_no_release": {"No release with a download found", "Nem található letölthető kiadás", "Keine Version mit Download gefunden", "Nie znaleziono wydania z plikiem do pobrania"},
	"err_comp_missing":    {"Missing in the archive: %s", "Hiányzik az archívumból: %s", "Fehlt im Archiv: %s", "Brak w archiwum: %s"},
	"err_comp_write":      {"Cannot write %s: %s", "Nem írható: %s (%s)", "%s kann nicht geschrieben werden: %s", "Nie można zapisać %s: %s"},
	"err_comp_needs_sl":   {"NVIDIA Streamline is required first", "Előbb az NVIDIA Streamline szükséges", "NVIDIA Streamline wird zuerst benötigt", "Najpierw wymagany jest NVIDIA Streamline"},

	// ---- Windows Defender exclusion
	"btn_defender":        {"ADD FOLDER TO DEFENDER EXCLUSIONS", "MAPPA HOZZÁADÁSA A DEFENDER KIVÉTELEKHEZ", "ORDNER ZU DEFENDER-AUSNAHMEN HINZUFÜGEN", "DODAJ FOLDER DO WYJĄTKÓW DEFENDERA"},
	"dlg_defender":        {"Windows Defender may report the game package downloaded from GitHub as a virus and delete it while it is being downloaded.\n\nYou can add the launcher folder to the Windows Defender exclusions, so it is not scanned. Windows will ask for administrator confirmation.\n\nOnly do this if you trust the download source (github.com/larpcity/larp).\n\nFolder:\n%s\n\nAdd it to the exclusions?", "A Windows Defender a GitHubról letöltött játékcsomagot vírusnak jelezheti, és letöltés közben törölheti.\n\nA launcher mappáját hozzáadhatod a Windows Defender kivételeihez, így azt nem vizsgálja. A Windows rendszergazdai megerősítést fog kérni.\n\nCsak akkor tedd, ha megbízol a letöltés forrásában (github.com/larpcity/larp).\n\nMappa:\n%s\n\nHozzáadod a kivételekhez?", "Windows Defender kann das von GitHub heruntergeladene Spielpaket als Virus melden und beim Download löschen.\n\nDu kannst den Launcher-Ordner zu den Ausnahmen von Windows Defender hinzufügen, damit er nicht gescannt wird. Windows fragt nach der Bestätigung des Administrators.\n\nTue das nur, wenn du der Download-Quelle vertraust (github.com/larpcity/larp).\n\nOrdner:\n%s\n\nZu den Ausnahmen hinzufügen?", "Windows Defender może zgłosić pakiet gry pobrany z GitHuba jako wirus i usunąć go podczas pobierania.\n\nMożesz dodać folder launchera do wyjątków Windows Defender, aby nie był skanowany. Windows poprosi o potwierdzenie administratora.\n\nZrób to tylko wtedy, gdy ufasz źródłu pobierania (github.com/larpcity/larp).\n\nFolder:\n%s\n\nDodać do wyjątków?"},
	"st_defender_ask":     {"Windows Defender", "Windows Defender", "Windows Defender", "Windows Defender"},
	"st_defender_wait":    {"Waiting for the administrator confirmation…", "Várakozás a rendszergazdai megerősítésre…", "Warte auf die Bestätigung des Administrators…", "Oczekiwanie na potwierdzenie administratora…"},
	"defender_ok":         {"Added to the Windows Defender exclusions.", "Hozzáadva a Windows Defender kivételeihez.", "Zu den Ausnahmen von Windows Defender hinzugefügt.", "Dodano do wyjątków Windows Defender."},
	"defender_failed":     {"Could not add the Defender exclusion: %s", "A Defender-kivétel hozzáadása nem sikerült: %s", "Die Defender-Ausnahme konnte nicht hinzugefügt werden: %s", "Nie udało się dodać wyjątku Defendera: %s"},
	"err_defender_cancel": {"cancelled", "megszakítva", "abgebrochen", "anulowano"},
	"err_defender_exit":   {"PowerShell exit code %d (Defender may be turned off or managed by another antivirus)", "PowerShell kilépési kód: %d (a Defender lehet, hogy ki van kapcsolva, vagy másik vírusirtó kezeli)", "PowerShell-Exitcode %d (Defender ist evtl. ausgeschaltet oder wird von einem anderen Virenscanner verwaltet)", "Kod wyjścia PowerShell: %d (Defender może być wyłączony lub zarządzany przez inny program antywirusowy)"},
	"err_defender_start":  {"cannot start PowerShell: %s", "a PowerShell nem indítható: %s", "PowerShell kann nicht gestartet werden: %s", "nie można uruchomić PowerShell: %s"},

	// ---- launcher self-update at start
	"st_launcher_check":    {"Checking for a launcher update…", "Launcher-frissítés keresése…", "Suche nach Launcher-Update…", "Sprawdzanie aktualizacji launchera…"},
	"st_launcher_updating": {"Updating the launcher to %s", "A launcher frissítése: %s", "Launcher wird aktualisiert auf %s", "Aktualizacja launchera do %s"},
	"st_launcher_restart":  {"Restarting the launcher…", "A launcher újraindul…", "Launcher wird neu gestartet…", "Ponowne uruchamianie launchera…"},

	// ---- launcher tab
	"lbl_language":       {"LANGUAGE", "NYELV", "SPRACHE", "JĘZYK"},
	"l_version":          {"Version %s", "Verzió: %s", "Version %s", "Wersja: %s"},
	"l_src_unset":        {"Update source: not set up yet", "Frissítési forrás: még nincs beállítva", "Update-Quelle: noch nicht eingerichtet", "Źródło aktualizacji: jeszcze nie skonfigurowano"},
	"l_src":              {"Update source: github.com/%s", "Frissítési forrás: github.com/%s", "Update-Quelle: github.com/%s", "Źródło aktualizacji: github.com/%s"},
	"btn_check_launcher": {"CHECK FOR LAUNCHER UPDATE", "LAUNCHER FRISSÍTÉSÉNEK KERESÉSE", "NACH LAUNCHER-UPDATE SUCHEN", "SPRAWDŹ AKTUALIZACJĘ LAUNCHERA"},
	"btn_update_to":      {"UPDATE TO %s", "FRISSÍTÉS: %s", "AKTUALISIEREN AUF %s", "AKTUALIZUJ DO %s"},
	"l_no_source":        {"No update source configured yet (launcherRepo in launcher.json).", "Még nincs frissítési forrás beállítva (launcherRepo a launcher.json-ban).", "Noch keine Update-Quelle konfiguriert (launcherRepo in launcher.json).", "Nie skonfigurowano jeszcze źródła aktualizacji (launcherRepo w launcher.json)."},
	"l_checking":         {"Checking for launcher updates…", "Launcher-frissítés keresése…", "Suche nach Launcher-Updates…", "Sprawdzanie aktualizacji launchera…"},
	"l_none":             {"No launcher release found.", "Nem található launcher kiadás.", "Keine Launcher-Version gefunden.", "Nie znaleziono wydania launchera."},
	"l_avail":            {"Update available: %s", "Frissítés érhető el: %s", "Update verfügbar: %s", "Dostępna aktualizacja: %s"},
	"l_uptodate":         {"The launcher is up to date.", "A launcher naprakész.", "Der Launcher ist auf dem neuesten Stand.", "Launcher jest aktualny."},
	"l_downloading":      {"Downloading launcher %s…", "Launcher letöltése: %s…", "Launcher %s wird heruntergeladen…", "Pobieranie launchera %s…"},
	"l_dl_bytes":         {"Downloading launcher… %s", "Launcher letöltése… %s", "Launcher wird heruntergeladen… %s", "Pobieranie launchera… %s"},
	"l_dl_pct":           {"Downloading launcher… %d%%", "Launcher letöltése… %d%%", "Launcher wird heruntergeladen… %d%%", "Pobieranie launchera… %d%%"},
	"l_failed":           {"Update failed: %s", "A frissítés sikertelen: %s", "Update fehlgeschlagen: %s", "Aktualizacja nie powiodła się: %s"},
	"l_done":             {"Updated. Please start the launcher again.", "Frissítve. Indítsd újra a launchert.", "Aktualisiert. Bitte starte den Launcher erneut.", "Zaktualizowano. Uruchom launcher ponownie."},

	// ---- status messages
	"st_starting":      {"Starting…", "Indul…", "Startet…", "Uruchamianie…"},
	"st_error":         {"Something went wrong", "Hiba történt", "Etwas ist schiefgelaufen", "Coś poszło nie tak"},
	"st_checking":      {"Checking for updates", "Frissítések keresése", "Suche nach Updates", "Sprawdzanie aktualizacji"},
	"st_contacting":    {"Contacting GitHub…", "Kapcsolódás a GitHubhoz…", "Verbindung zu GitHub…", "Łączenie z GitHub…"},
	"st_ready":         {"Ready to play", "Készen áll az indításra", "Bereit zum Spielen", "Gotowe do gry"},
	"st_ready_partial": {"Ready to play (not fully updated)", "Készen áll az indításra (nincs teljesen frissítve)", "Bereit zum Spielen (nicht vollständig aktualisiert)", "Gotowe do gry (nie w pełni zaktualizowano)"},
	"st_no_check":      {"Couldn't check for updates: %s", "Nem sikerült frissítést keresni: %s", "Updates konnten nicht geprüft werden: %s", "Nie udało się sprawdzić aktualizacji: %s"},
	"st_decision":      {"Waiting for your decision", "Várakozás a döntésedre", "Warte auf deine Entscheidung", "Oczekiwanie na Twoją decyzję"},
	"st_decision_sub":  {"%s has no UPDATE package.", "A(z) %s verzióhoz nincs UPDATE csomag.", "Für %s gibt es kein UPDATE-Paket.", "Wersja %s nie ma pakietu UPDATE."},
	"dlg_fallback": {
		"%s has no UPDATE package, only the FULL package%s.\n\nYes: download the FULL package and continue updating\nNo: stop updating at the current version",
		"A(z) %s verzióhoz nincs UPDATE csomag, csak FULL csomag%s.\n\nIgen: a FULL csomag letöltése és a frissítés folytatása\nNem: a frissítés leállítása a jelenlegi verziónál",
		"Für %s gibt es kein UPDATE-Paket, nur das FULL-Paket%s.\n\nJa: FULL-Paket herunterladen und weiter aktualisieren\nNein: Aktualisierung bei der aktuellen Version beenden",
		"Wersja %s nie ma pakietu UPDATE, tylko pakiet FULL%s.\n\nTak: pobierz pakiet FULL i kontynuuj aktualizację\nNie: zatrzymaj aktualizację na obecnej wersji",
	},
	"st_stopped":            {"Update stopped before %s (no UPDATE package).", "A frissítés leállt a(z) %s előtt (nincs UPDATE csomag).", "Update vor %s gestoppt (kein UPDATE-Paket).", "Aktualizacja zatrzymana przed %s (brak pakietu UPDATE)."},
	"st_upd_failed":         {"Update to %s failed: %s", "Frissítés ide: %s sikertelen: %s", "Update auf %s fehlgeschlagen: %s", "Aktualizacja do %s nie powiodła się: %s"},
	"st_install_done":       {"Installation complete", "A telepítés kész", "Installation abgeschlossen", "Instalacja zakończona"},
	"st_update_done":        {"Update complete - %s", "A frissítés kész - %s", "Update abgeschlossen - %s", "Aktualizacja zakończona - %s"},
	"st_uptodate":           {"LARP is up to date.", "A LARP naprakész.", "LARP ist auf dem neuesten Stand.", "LARP jest aktualny."},
	"st_select_folder":      {"Select your game folder", "Válaszd ki a játék mappáját", "Wähle deinen Spielordner", "Wybierz folder gry"},
	"st_select_folder_sub":  {"Choose the folder where the game is installed.", "Válaszd ki a mappát, ahová a játék telepítve van.", "Wähle den Ordner, in dem das Spiel installiert ist.", "Wybierz folder, w którym zainstalowano grę."},
	"st_folder_none":        {"No game folder selected yet - use GAME FOLDER to set it.", "Még nincs játékmappa kiválasztva – állítsd be a JÁTÉKMAPPA gombbal.", "Noch kein Spielordner gewählt – lege ihn mit SPIELORDNER fest.", "Nie wybrano jeszcze folderu gry – ustaw go przyciskiem FOLDER GRY."},
	"st_folder_save_fail":   {"Could not save game folder", "A játékmappa mentése nem sikerült", "Spielordner konnte nicht gespeichert werden", "Nie udało się zapisać folderu gry"},
	"note_folder_save_fail": {"Could not save game folder: %s", "A játékmappa mentése nem sikerült: %s", "Spielordner konnte nicht gespeichert werden: %s", "Nie udało się zapisać folderu gry: %s"},

	// ---- install / update progress
	"inst_installing":       {"Installing LARP %s%s", "LARP telepítése: %s%s", "LARP %s wird installiert%s", "Instalowanie LARP %s%s"},
	"inst_updating":         {"Updating LARP to %s%s", "LARP frissítése erre: %s%s", "LARP wird auf %s aktualisiert%s", "Aktualizowanie LARP do %s%s"},
	"inst_preparing":        {"Preparing download…", "Letöltés előkészítése…", "Download wird vorbereitet…", "Przygotowywanie pobierania…"},
	"inst_installing_files": {"Installing %s%s", "%s telepítése%s", "%s wird installiert%s", "Instalowanie %s%s"},
	"inst_extracting":       {"Extracting…", "Kicsomagolás…", "Entpacken…", "Rozpakowywanie…"},
	"inst_extracting_pct":   {"Extracting…  %d%%", "Kicsomagolás…  %d%%", "Entpacken…  %d%%", "Rozpakowywanie…  %d%%"},
	"inst_downloading":      {"Downloading %s%s", "%s letöltése%s", "%s wird heruntergeladen%s", "Pobieranie %s%s"},
	"inst_starting":         {"Starting download…", "Letöltés indítása…", "Download startet…", "Rozpoczynanie pobierania…"},
	"dl_progress":           {"%s / %s   ·   %s/s   ·   %d%%", "%s / %s   ·   %s/s   ·   %d%%", "%s / %s   ·   %s/s   ·   %d%%", "%s / %s   ·   %s/s   ·   %d%%"},
	"dl_progress_nototal":   {"%s   ·   %s/s", "%s   ·   %s/s", "%s   ·   %s/s", "%s   ·   %s/s"},

	// ---- launching
	"play_need_folder": {"The game folder is required before launching.", "Az indítás előtt meg kell adni a játékmappát.", "Vor dem Start muss der Spielordner angegeben werden.", "Przed uruchomieniem wymagany jest folder gry."},
	"play_running":     {"LARP is running (%s)", "A LARP fut (%s)", "LARP läuft (%s)", "LARP działa (%s)"},
	"play_running_sub": {"Close the console window when you are done.", "Zárd be a konzolablakot, ha végeztél.", "Schließe das Konsolenfenster, wenn du fertig bist.", "Zamknij okno konsoli, gdy skończysz."},
	"play_read_fail":   {"Could not read %s", "Nem sikerült beolvasni: %s", "%s konnte nicht gelesen werden", "Nie udało się odczytać %s"},
	"play_prep_fail":   {"Could not prepare launch script", "Az indítóscript előkészítése nem sikerült", "Startskript konnte nicht vorbereitet werden", "Nie udało się przygotować skryptu uruchamiającego"},
	"play_start_fail":  {"Could not start LARP", "A LARP indítása nem sikerült", "LARP konnte nicht gestartet werden", "Nie udało się uruchomić LARP"},

	// ---- fatal startup errors
	"fatal_location": {"Cannot determine launcher location: %s", "A launcher helye nem állapítható meg: %s", "Speicherort des Launchers konnte nicht ermittelt werden: %s", "Nie można ustalić lokalizacji launchera: %s"},
	"fatal_class":    {"RegisterClass failed: %s", "A RegisterClass sikertelen: %s", "RegisterClass fehlgeschlagen: %s", "RegisterClass nie powiodło się: %s"},
	"fatal_window":   {"CreateWindow failed: %s", "A CreateWindow sikertelen: %s", "CreateWindow fehlgeschlagen: %s", "CreateWindow nie powiodło się: %s"},

	// ---- errors (logic.go)
	"err_internal":           {"Internal error: %s", "Belső hiba: %s", "Interner Fehler: %s", "Błąd wewnętrzny: %s"},
	"err_no_launch":          {"Larp\\bin\\launch.ps1 was not found after installing", "A Larp\\bin\\launch.ps1 nem található a telepítés után", "Larp\\bin\\launch.ps1 wurde nach der Installation nicht gefunden", "Nie znaleziono Larp\\bin\\launch.ps1 po instalacji"},
	"err_github_unreachable": {"Cannot reach GitHub: %s", "A GitHub nem érhető el: %s", "GitHub ist nicht erreichbar: %s", "Brak połączenia z GitHub: %s"},
	"err_rate_limit":         {"GitHub rate limit reached, try again later", "A GitHub kérésszám-korlátja elérve, próbáld később", "GitHub-Anfragelimit erreicht, versuche es später erneut", "Osiągnięto limit zapytań GitHub, spróbuj później"},
	"err_github_http":        {"GitHub API returned HTTP %d", "A GitHub API HTTP %d hibakódot adott", "Die GitHub-API lieferte HTTP %d", "API GitHub zwróciło HTTP %d"},
	"err_github_bad":         {"Bad response from GitHub: %s", "Hibás válasz a GitHubtól: %s", "Ungültige Antwort von GitHub: %s", "Nieprawidłowa odpowiedź z GitHub: %s"},
	"err_no_full":            {"No %s FULL package found in the GitHub releases", "Nem található %s FULL csomag a GitHub kiadásai között", "Kein %s-FULL-Paket in den GitHub-Releases gefunden", "Nie znaleziono pakietu %s FULL w wydaniach GitHub"},
	"err_dl_failed":          {"Download failed: %s", "A letöltés sikertelen: %s", "Download fehlgeschlagen: %s", "Pobieranie nie powiodło się: %s"},
	"err_dl_http":            {"Download failed: HTTP %d", "A letöltés sikertelen: HTTP %d", "Download fehlgeschlagen: HTTP %d", "Pobieranie nie powiodło się: HTTP %d"},
	"err_dl_interrupted":     {"Download interrupted: %s", "A letöltés megszakadt: %s", "Download unterbrochen: %s", "Pobieranie przerwane: %s"},
	"err_dl_incomplete":      {"Download incomplete (%d of %d bytes)", "A letöltés hiányos (%d / %d bájt)", "Download unvollständig (%d von %d Bytes)", "Pobieranie niekompletne (%d z %d bajtów)"},
	"err_checksum":           {"Checksum mismatch, the downloaded file is corrupt", "Ellenőrzőösszeg-eltérés, a letöltött fájl sérült", "Prüfsumme stimmt nicht überein, die Datei ist beschädigt", "Niezgodna suma kontrolna, pobrany plik jest uszkodzony"},
	"err_bad_archive":        {"Bad archive: %s", "Hibás archívum: %s", "Ungültiges Archiv: %s", "Nieprawidłowe archiwum: %s"},
	"err_unsafe_path":        {"Unsafe path in archive: %s", "Veszélyes útvonal az archívumban: %s", "Unsicherer Pfad im Archiv: %s", "Niebezpieczna ścieżka w archiwum: %s"},
	"err_cannot_write":       {"Cannot write %s: %s", "Nem írható: %s: %s", "%s kann nicht geschrieben werden: %s", "Nie można zapisać %s: %s"},
	"err_cannot_replace":     {"Cannot replace %s (is the game still running?): %s", "Nem cserélhető: %s (fut még a játék?): %s", "%s kann nicht ersetzt werden (läuft das Spiel noch?): %s", "Nie można zastąpić %s (czy gra nadal działa?): %s"},
	"err_no_package":         {"The release has no usable package", "A kiadásban nincs használható csomag", "Die Version enthält kein verwendbares Paket", "Wydanie nie zawiera użytecznego pakietu"},
	"err_cannot_write_dir":   {"Cannot write next to the launcher (%s): %s", "Nem írható a launcher mellé (%s): %s", "Neben dem Launcher kann nicht geschrieben werden (%s): %s", "Nie można zapisywać obok launchera (%s): %s"},
	"err_launcher_replace":   {"Cannot replace the launcher: %s", "A launcher nem cserélhető le: %s", "Der Launcher kann nicht ersetzt werden: %s", "Nie można zastąpić launchera: %s"},
	"err_no_exe_in_zip":      {"No .exe found in the launcher archive", "Nincs .exe a launcher archívumban", "Keine .exe im Launcher-Archiv gefunden", "Brak pliku .exe w archiwum launchera"},
}
