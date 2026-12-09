package main

// Portable (non-GUI) part of the launcher: release lookup, version compare,
// download, safe zip extraction, game-dir.txt handling.

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	defaultRepo = "larpcity/larp"
	// Old owner name: used as a fallback while the old name keeps working.
	legacyRepo = "gamingwithhomie/larp"
	// Default source of launcher self-updates.
	defaultLauncherRepo = "ndonat713/larp-launcher"
	userAgent           = "LarpLauncher/1.0"
	larpDirName         = "Larp"
)

var apiBase = "https://api.github.com"

// ---------------------------------------------------------------- config

// Config is optional (launcher.json next to the exe). Everything has a default.
type Config struct {
	Repo        string `json:"repo"`
	FullAsset   string `json:"fullAsset"`   // regex matched against asset names
	UpdateAsset string `json:"updateAsset"` // regex matched against asset names
	// AMD packages (same idea as above, used when the AMD variant is selected).
	FullAssetAmd   string `json:"fullAssetAmd"`
	UpdateAssetAmd string `json:"updateAssetAmd"`
	// GitHub repo ("owner/name") whose releases carry the launcher itself.
	LauncherRepo string `json:"launcherRepo"`

	// Variant is chosen at runtime (not read from launcher.json): "nvidia" (default) or "amd".
	Variant string `json:"-"`
}

// variant returns "amd" or "nvidia" (anything else counts as nvidia).
func (c Config) variant() string {
	if c.Variant == "amd" {
		return "amd"
	}
	return "nvidia"
}

func loadConfig(exeDir string) Config {
	c := Config{Repo: defaultRepo, LauncherRepo: defaultLauncherRepo}
	if b, err := os.ReadFile(filepath.Join(exeDir, "launcher.json")); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	if strings.TrimSpace(c.Repo) == "" {
		c.Repo = defaultRepo
	}
	if strings.TrimSpace(c.LauncherRepo) == "" {
		c.LauncherRepo = defaultLauncherRepo
	}
	return c
}

// ---------------------------------------------------------------- versions

type Version [3]int

var verRe = regexp.MustCompile(`^[vV]?(\d{1,3})\.(\d{1,4})\.(\d{1,4})(?:[-+].*)?$`)

func parseVersion(s string) (Version, bool) {
	m := verRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return Version{}, false
	}
	var v Version
	for i := 0; i < 3; i++ {
		v[i], _ = strconv.Atoi(m[i+1])
	}
	return v, true
}

func (v Version) Less(o Version) bool {
	for i := 0; i < 3; i++ {
		if v[i] != o[i] {
			return v[i] < o[i]
		}
	}
	return false
}

func (v Version) String() string { return fmt.Sprintf("v%d.%d.%d", v[0], v[1], v[2]) }

// ---------------------------------------------------------------- BUILD.txt

type BuildInfo struct {
	Title      string // first line, e.g. "LARP v1.1.11 - Windows (NVIDIA) [Stable]"
	Version    Version
	HasVersion bool
	Commit     string
	Shader     string // e.g. "NONE (0 shader files modified)"
}

var (
	buildVerRe = regexp.MustCompile(`(?i)\bLARP\s+v?(\d+\.\d+\.\d+)`)
	commitRe   = regexp.MustCompile(`(?i)@\s*([0-9a-f]{7,40})\b`)
)

func parseBuild(text string) BuildInfo {
	text = strings.TrimPrefix(text, "\ufeff")
	var b BuildInfo
	for _, ln := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		if b.Title == "" {
			b.Title = ln
			if m := buildVerRe.FindStringSubmatch(ln); m != nil {
				b.Version, b.HasVersion = parseVersion(m[1])
			}
			continue
		}
		low := strings.ToLower(ln)
		switch {
		case strings.HasPrefix(low, "branch:"):
			if m := commitRe.FindStringSubmatch(ln); m != nil {
				b.Commit = m[1]
			}
		case strings.HasPrefix(low, "shader cache impact"):
			if i := strings.LastIndex(ln, ": "); i >= 0 {
				b.Shader = strings.TrimSpace(ln[i+2:])
			}
		}
	}
	return b
}

// Local describes what is installed next to the launcher.
type Local struct {
	HasDir bool
	HasVer bool
	Ver    Version
	Info   BuildInfo
	// Variant of the installed build: "nvidia", "amd" or "" (unknown).
	Variant string
}

var variantTitleRe = regexp.MustCompile(`(?i)\((nvidia|amd)\)`)

func readLocal(larpDir string) Local {
	var l Local
	if st, err := os.Stat(larpDir); err == nil && st.IsDir() {
		l.HasDir = true
	}
	if b, err := os.ReadFile(filepath.Join(larpDir, "BUILD.txt")); err == nil {
		l.Info = parseBuild(string(b))
		l.Ver, l.HasVer = l.Info.Version, l.Info.HasVersion
		if m := variantTitleRe.FindStringSubmatch(l.Info.Title); m != nil {
			l.Variant = strings.ToLower(m[1])
		}
	}
	// Marker written by the launcher after each install: "<tag>|<variant>".
	marker := ""
	if b, err := os.ReadFile(filepath.Join(larpDir, ".launcher-version")); err == nil {
		marker = strings.TrimSpace(string(b))
	}
	mTag, mVar, _ := strings.Cut(marker, "|")
	if l.Variant == "" && (mVar == "nvidia" || mVar == "amd") {
		l.Variant = mVar
	}
	// Fallback only when BUILD.txt is missing or has no version: marker written after installs.
	if !l.HasVer {
		if mv, ok := parseVersion(mTag); ok {
			l.Ver, l.HasVer = mv, true
		}
	}
	return l
}

// ---------------------------------------------------------------- releases

type Asset struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	URL    string `json:"browser_download_url"`
	Digest string `json:"digest"` // "sha256:<hex>" when GitHub provides it
}

type Release struct {
	Tag        string  `json:"tag_name"`
	Name       string  `json:"name"`
	Draft      bool    `json:"draft"`
	Prerelease bool    `json:"prerelease"`
	Assets     []Asset `json:"assets"`
}

func fetchReleases(ctx context.Context, c *http.Client, repo string) ([]Release, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", apiBase+"/repos/"+repo+"/releases?per_page=50", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := c.Do(req)
	if err != nil {
		return nil, kerr("err_github_unreachable", err.Error())
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == 403 || resp.StatusCode == 429:
		return nil, kerr("err_rate_limit")
	case resp.StatusCode != 200:
		return nil, kerr("err_github_http", resp.StatusCode)
	}
	var rels []Release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&rels); err != nil {
		return nil, kerr("err_github_bad", err.Error())
	}
	return rels, nil
}

// fetchReleasesFor loads the releases of cfg.Repo; with the default repo it falls
// back to the legacy owner name if the new one cannot be read.
func fetchReleasesFor(ctx context.Context, c *http.Client, cfg Config) ([]Release, error) {
	rels, err := fetchReleases(ctx, c, cfg.Repo)
	if err != nil && cfg.Repo == defaultRepo {
		if r2, err2 := fetchReleases(ctx, c, legacyRepo); err2 == nil {
			return r2, nil
		}
	}
	return rels, err
}

var (
	badWords  = []string{"linux", "proton", "source", "tooling", "symbols", "pdb"}
	updWords  = []string{"update", "patch", "delta", "upd"}
	skipRelRe = regexp.MustCompile(`(?i)\b(linux|proton|test)\b`)
	// A release NAME may mention Linux next to Windows ("... NVIDIA, AMD and Linux"), so only
	// proton / test in the name mark a non-Windows or test release; the tag keeps the full check.
	skipNameRe = regexp.MustCompile(`(?i)\b(proton|test)\b`)
)

func hasAny(s string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// chooseAsset picks the FULL or UPDATE zip of a release. launcher.json regexes
// win over the built-in name heuristics.
//
// GPU variants: AMD packages carry "amd" in their name (larp-v1.2.1-windows-amd-FULL.zip).
// For NVIDIA, packages named "nvidia" and packages without any vendor name
// (larp-v1.2.1-windows-FULL.zip) are accepted, AMD packages are never used.
func chooseAsset(r Release, kind string, cfg Config) *Asset {
	v := cfg.variant()
	pat := cfg.FullAsset
	if kind == "update" {
		pat = cfg.UpdateAsset
	}
	if v == "amd" {
		pat = cfg.FullAssetAmd
		if kind == "update" {
			pat = cfg.UpdateAssetAmd
		}
	}
	if strings.TrimSpace(pat) != "" {
		re, err := regexp.Compile("(?i)" + pat)
		if err != nil {
			return nil
		}
		for i := range r.Assets {
			if re.MatchString(r.Assets[i].Name) {
				return &r.Assets[i]
			}
		}
		return nil
	}
	best, pick := 0, (*Asset)(nil)
	for i := range r.Assets {
		a := &r.Assets[i]
		n := strings.ToLower(a.Name)
		if !strings.HasSuffix(n, ".zip") || hasAny(n, badWords...) {
			continue
		}
		isAMD := strings.Contains(n, "amd")
		if (v == "amd") != isAMD {
			continue
		}
		isUpd := hasAny(n, updWords...)
		score := 1
		if kind == "update" {
			if !isUpd {
				continue
			}
		} else {
			if isUpd {
				continue
			}
			if strings.Contains(n, "full") {
				score += 10
			}
			if hasAny(n, "windows", "win") {
				score += 3
			}
			if strings.Contains(n, "nvidia") {
				score += 2
			}
		}
		if score > best {
			best, pick = score, a
		}
	}
	return pick
}

type relVer struct {
	r *Release
	v Version
}

// eligible returns the usable stable releases sorted by version (oldest first, one per
// version). need: "full" = must carry a FULL package, "any" = FULL or UPDATE package.
func eligible(rels []Release, cfg Config, need string) []relVer {
	var out []relVer
	seen := map[Version]bool{}
	for i := range rels {
		r := &rels[i]
		if r.Draft || r.Prerelease {
			continue
		}
		v, ok := parseVersion(r.Tag)
		if !ok || skipRelRe.MatchString(r.Tag) || skipNameRe.MatchString(r.Name) || seen[v] {
			continue
		}
		hasFull := chooseAsset(*r, "full", cfg) != nil
		hasUpd := chooseAsset(*r, "update", cfg) != nil
		if (need == "full" && !hasFull) || (need == "any" && !hasFull && !hasUpd) {
			continue
		}
		seen[v] = true
		out = append(out, relVer{r, v})
	}
	sort.Slice(out, func(a, b int) bool { return out[a].v.Less(out[b].v) })
	return out
}

// pickLatest returns the newest eligible release.
func pickLatest(rels []Release, cfg Config, need string) (*Release, Version) {
	all := eligible(rels, cfg, need)
	if len(all) == 0 {
		return nil, Version{}
	}
	return all[len(all)-1].r, all[len(all)-1].v
}

type Plan struct {
	Kind    string // "full" | "update"
	Release *Release
	Asset   *Asset
	Version Version
	Variant string // "nvidia" | "amd"
	// Fallback: an update step that has no UPDATE package and would use the FULL package.
	Fallback bool
}

// makePlans returns the install steps. Fresh install: one step (newest FULL package).
// Existing install: one UPDATE step per release newer than the installed version,
// oldest first, so the game is updated version by version (not straight to the latest).
// An empty result means "up to date".
func makePlans(l Local, rels []Release, cfg Config) ([]Plan, error) {
	if !l.HasVer {
		r, v := pickLatest(rels, cfg, "full")
		if r == nil {
			return nil, kerr("err_no_full", strings.ToUpper(cfg.variant()))
		}
		return []Plan{{Kind: "full", Release: r, Asset: chooseAsset(*r, "full", cfg), Version: v, Variant: cfg.variant()}}, nil
	}
	var plans []Plan
	for _, rv := range eligible(rels, cfg, "any") {
		if !l.Ver.Less(rv.v) {
			continue
		}
		a := chooseAsset(*rv.r, "update", cfg)
		fallback := false
		if a == nil { // release has no separate update package: FULL package (the UI asks first)
			a, fallback = chooseAsset(*rv.r, "full", cfg), true
		}
		if a != nil {
			plans = append(plans, Plan{Kind: "update", Release: rv.r, Asset: a, Version: rv.v, Variant: cfg.variant(), Fallback: fallback})
		}
	}
	return plans, nil
}

// ---------------------------------------------------------------- download

type Progress func(done, total int64)

type countWriter struct {
	done, total int64
	prog        Progress
	onWrite     func()
}

func (c *countWriter) Write(p []byte) (int, error) {
	c.done += int64(len(p))
	if c.onWrite != nil {
		c.onWrite()
	}
	if c.prog != nil {
		c.prog(c.done, c.total)
	}
	return len(p), nil
}

func download(ctx context.Context, c *http.Client, a *Asset, dest string, prog Progress) error {
	// Abort when no bytes arrive for 60 s.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	idle := time.AfterFunc(60*time.Second, cancel)
	defer idle.Stop()

	req, err := http.NewRequestWithContext(ctx, "GET", a.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/octet-stream")
	resp, err := c.Do(req)
	if err != nil {
		return kerr("err_dl_failed", err.Error())
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return kerr("err_dl_http", resp.StatusCode)
	}
	total := resp.ContentLength
	if total <= 0 {
		total = a.Size
	}
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	h := sha256.New()
	cw := &countWriter{total: total, prog: prog, onWrite: func() { idle.Reset(60 * time.Second) }}
	n, err := io.Copy(io.MultiWriter(f, h, cw), resp.Body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return kerr("err_dl_interrupted", err.Error())
	}
	if a.Size > 0 && n != a.Size {
		return kerr("err_dl_incomplete", n, a.Size)
	}
	if d := strings.ToLower(a.Digest); strings.HasPrefix(d, "sha256:") {
		if got := hex.EncodeToString(h.Sum(nil)); got != strings.TrimPrefix(d, "sha256:") {
			return kerr("err_checksum")
		}
	}
	if prog != nil {
		prog(n, n)
	}
	return nil
}

// ---------------------------------------------------------------- extraction

type zipItem struct {
	f      *zip.File
	target string
	rel    string // path relative to the Larp folder, slash separated
}

func isInside(base, target string) bool {
	rel, err := filepath.Rel(base, target)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// extractZip unpacks a release zip so that the result is exeDir/Larp/....
// Works for zips that contain a top-level "Larp/" folder and for flat zips.
// Existing files are overwritten (via temp file + rename); game-dir.txt
// is never overwritten.
func extractZip(zipPath, exeDir string, prog Progress) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return kerr("err_bad_archive", err.Error())
	}
	defer zr.Close()

	larpDir := filepath.Join(exeDir, larpDirName)
	type ent struct {
		f    *zip.File
		name string
	}
	var ents []ent
	for _, f := range zr.File {
		name := strings.TrimPrefix(strings.ReplaceAll(f.Name, "\\", "/"), "./")
		if name == "" || strings.HasPrefix(name, "__MACOSX/") {
			continue
		}
		if strings.Contains(name, ":") || strings.HasPrefix(name, "/") || path.Clean(name) == ".." || strings.HasPrefix(path.Clean(name), "../") {
			return kerr("err_unsafe_path", f.Name)
		}
		ents = append(ents, ent{f, name})
	}

	// If the archive has a top-level "Larp/" folder, only that folder is installed
	// (files outside it are ignored). Otherwise the whole archive goes into Larp/.
	base := ""
	for _, e := range ents {
		if strings.HasPrefix(strings.ToLower(e.name), strings.ToLower(larpDirName)+"/") {
			base = larpDirName + "/"
			break
		}
	}
	if base != "" {
		kept := ents[:0]
		for _, e := range ents {
			if strings.HasPrefix(strings.ToLower(e.name), strings.ToLower(base)) {
				kept = append(kept, e)
			}
		}
		ents = kept
	}

	// Additional wrapper folders: a single top-level folder shared by every file that is
	// "Larp" again or looks like a package folder (e.g. "larp-v1.1.12-...-UPDATE") and is
	// not a real content folder of the installed game.
	wrap := ""
	for {
		top := ""
		for _, e := range ents {
			if e.f.FileInfo().IsDir() {
				continue
			}
			rest := e.name[len(base):]
			if !strings.HasPrefix(strings.ToLower(rest), strings.ToLower(wrap)) {
				top = ""
				break
			}
			rest = rest[len(wrap):]
			k := strings.Index(rest, "/")
			if k <= 0 {
				top = ""
				break
			}
			if top == "" {
				top = rest[:k]
			} else if !strings.EqualFold(top, rest[:k]) {
				top = ""
				break
			}
		}
		if top == "" {
			break
		}
		lt := strings.ToLower(top)
		isWrapper := lt == strings.ToLower(larpDirName) || (strings.Contains(lt, "larp") && !isDir(filepath.Join(larpDir, wrap, top)))
		if !isWrapper {
			break
		}
		wrap += top + "/"
	}
	strip := base + wrap

	var items []zipItem
	var total int64
	for _, e := range ents {
		rel := path.Clean(e.name)
		if strip != "" {
			if !strings.HasPrefix(strings.ToLower(rel+"/"), strings.ToLower(strip)) {
				continue
			}
			rel = strings.TrimSuffix((rel + "/")[len(strip):], "/") // drop the wrapper prefix
			if rel == "" {
				continue
			}
		}
		target := filepath.Join(larpDir, filepath.FromSlash(rel))
		if !isInside(larpDir, target) {
			return kerr("err_unsafe_path", e.f.Name)
		}
		if e.f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		items = append(items, zipItem{e.f, target, rel})
		total += int64(e.f.UncompressedSize64)
	}
	if err := os.MkdirAll(larpDir, 0o755); err != nil {
		return err
	}

	var done int64
	for _, it := range items {
		if strings.EqualFold(it.rel, "game-dir.txt") {
			if _, err := os.Stat(it.target); err == nil {
				done += int64(it.f.UncompressedSize64)
				continue
			}
		}
		if err := extractOne(it, func(n int64) {
			done += n
			if prog != nil {
				prog(done, total)
			}
		}); err != nil {
			return err
		}
	}
	if prog != nil {
		prog(total, total)
	}
	return nil
}

func extractOne(it zipItem, add func(int64)) error {
	if err := os.MkdirAll(filepath.Dir(it.target), 0o755); err != nil {
		return err
	}
	src, err := it.f.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	tmp := it.target + ".larp-tmp"
	dst, err := os.Create(tmp)
	if err != nil {
		return kerr("err_cannot_write", it.rel, err.Error())
	}
	_, err = io.Copy(dst, io.TeeReader(src, writerFunc(func(n int) { add(int64(n)) })))
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return kerr("err_cannot_write", it.rel, err.Error())
	}
	if err := os.Rename(tmp, it.target); err != nil {
		os.Remove(tmp)
		return kerr("err_cannot_replace", it.rel, err.Error())
	}
	return nil
}

type writerFunc func(n int)

func (w writerFunc) Write(p []byte) (int, error) { w(len(p)); return len(p), nil }

// installPlan downloads the plan's asset next to the exe, extracts it, and
// records the installed tag. phase is called with "download" then "extract".
func installPlan(ctx context.Context, c *http.Client, exeDir string, p Plan, phase func(string), prog Progress) error {
	if p.Asset == nil {
		return kerr("err_no_package")
	}
	tmp, err := os.CreateTemp(exeDir, ".larp-download-*.zip")
	if err != nil {
		return kerr("err_cannot_write_dir", exeDir, err.Error())
	}
	name := tmp.Name()
	tmp.Close()
	defer os.Remove(name)

	phase("download")
	if err := download(ctx, c, p.Asset, name, prog); err != nil {
		return err
	}
	phase("extract")
	if err := extractZip(name, exeDir, prog); err != nil {
		return err
	}
	larpDir := filepath.Join(exeDir, larpDirName)
	if err := os.MkdirAll(larpDir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(larpDir, ".launcher-version"), []byte(p.Release.Tag+"|"+p.Variant), 0o644)
}

func cleanupTemp(exeDir string) {
	for _, pat := range []string{".larp-download-*.zip", ".larp-comp-*.zip"} {
		m, _ := filepath.Glob(filepath.Join(exeDir, pat))
		for _, f := range m {
			os.Remove(f)
		}
	}
}

// ---------------------------------------------------------------- game-dir.txt

func gameDirFile(larpDir string) string { return filepath.Join(larpDir, "game-dir.txt") }

// ensureGameDirFile creates Larp/game-dir.txt (empty) if it does not exist.
func ensureGameDirFile(larpDir string) error {
	p := gameDirFile(larpDir)
	if _, err := os.Stat(p); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, nil, 0o644)
}

func readGameDir(larpDir string) string {
	b, err := os.ReadFile(gameDirFile(larpDir))
	if err != nil {
		return ""
	}
	s := strings.TrimPrefix(string(b), "\ufeff")
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

func writeGameDir(larpDir, dir string) error {
	if err := os.MkdirAll(filepath.Dir(gameDirFile(larpDir)), 0o755); err != nil {
		return err
	}
	return os.WriteFile(gameDirFile(larpDir), []byte(dir), 0o644) // UTF-8, no BOM, no newline
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// ---------------------------------------------------------------- misc

func fmtBytes(n int64) string {
	const k = 1024.0
	f := float64(n)
	switch {
	case f >= k*k*k:
		return fmt.Sprintf("%.2f GB", f/(k*k*k))
	case f >= k*k:
		return fmt.Sprintf("%.1f MB", f/(k*k))
	case f >= k:
		return fmt.Sprintf("%.0f KB", f/k)
	}
	return fmt.Sprintf("%d B", n)
}

func shorten(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n-1]) + "…"
}

// ---------------------------------------------------------------- series-x/s.cmd

// transformCmd adapts the content of Larp\series-x.cmd / series-s.cmd:
//   - debug off: "pause" lines (and a trailing "& pause") are removed
//   - skipIntro off: " -Intro" is added to the launch.ps1 command (before %*)
//
// Everything else (encoding, line endings, other lines) is kept as is, so
// changes to the cmd files are picked up automatically.
func transformCmd(content string, skipIntro, debug bool) string {
	lines := strings.Split(content, "\n")
	out := make([]string, 0, len(lines))
	for _, ln := range lines {
		cr := ""
		body := ln
		if strings.HasSuffix(body, "\r") {
			cr, body = "\r", strings.TrimSuffix(body, "\r")
		}
		low := strings.ToLower(strings.TrimSpace(body))
		if !debug {
			if low == "pause" || strings.HasPrefix(low, "pause ") || strings.HasPrefix(low, "pause>") {
				continue
			}
			if strings.HasSuffix(low, "& pause") || strings.HasSuffix(low, "&pause") {
				i := strings.LastIndex(body, "&")
				body = strings.TrimRight(body[:i], " \t")
				low = strings.ToLower(strings.TrimSpace(body))
			}
		}
		if !skipIntro && strings.Contains(low, "launch.ps1") && !strings.Contains(low, "-intro") {
			if i := strings.LastIndex(body, "%*"); i >= 0 {
				body = strings.TrimRight(body[:i], " \t") + " -Intro " + body[i:]
			} else {
				body = strings.TrimRight(body, " \t") + " -Intro"
			}
		}
		out = append(out, body+cr)
	}
	return strings.Join(out, "\n")
}

// findSeriesCmd locates Larp\series-x.cmd or series-s.cmd (case-insensitive).
func findSeriesCmd(larpDir, series string) string {
	want := "series-x.cmd"
	if series == "S" {
		want = "series-s.cmd"
	}
	ents, err := os.ReadDir(larpDir)
	if err != nil {
		return ""
	}
	for _, e := range ents {
		if !e.IsDir() && strings.EqualFold(e.Name(), want) {
			return filepath.Join(larpDir, e.Name())
		}
	}
	return ""
}

// ---------------------------------------------------------------- launcher self-update

var launcherVersion = "1.1.4" // overridable: -ldflags "-X main.launcherVersion=1.0.1"

var launcherTagRe = regexp.MustCompile(`(\d{1,3}\.\d{1,4}\.\d{1,4})`)

func chooseLauncherAsset(r Release) *Asset {
	for i := range r.Assets {
		n := strings.ToLower(r.Assets[i].Name)
		if strings.Contains(n, "launcher") && (strings.HasSuffix(n, ".exe") || strings.HasSuffix(n, ".zip")) {
			return &r.Assets[i]
		}
	}
	return nil
}

// latestLauncher returns the newest stable release that carries a launcher asset.
// Tags like "v1.2.0" or "launcher-v1.2.0" are accepted.
func latestLauncher(rels []Release) (*Release, Version, *Asset) {
	var best *Release
	var bv Version
	var ba *Asset
	for i := range rels {
		r := &rels[i]
		if r.Draft || r.Prerelease {
			continue
		}
		m := launcherTagRe.FindString(r.Tag)
		v, ok := parseVersion(m)
		a := chooseLauncherAsset(*r)
		if !ok || a == nil {
			continue
		}
		if best == nil || bv.Less(v) {
			best, bv, ba = r, v, a
		}
	}
	return best, bv, ba
}

// installLauncherUpdate downloads the asset (.exe or .zip containing an .exe) and
// swaps it in place of the running exe (the old one is kept as <exe>.old).
func installLauncherUpdate(ctx context.Context, c *http.Client, exePath string, a *Asset, prog Progress) error {
	dir := filepath.Dir(exePath)
	tmp, err := os.CreateTemp(dir, ".launcher-dl-*")
	if err != nil {
		return kerr("err_cannot_write_dir", dir, err.Error())
	}
	name := tmp.Name()
	tmp.Close()
	defer os.Remove(name)
	if err := download(ctx, c, a, name, prog); err != nil {
		return err
	}
	newPath := exePath + ".new"
	if strings.HasSuffix(strings.ToLower(a.Name), ".zip") {
		if err := extractExeFromZip(name, newPath); err != nil {
			return err
		}
	} else if err := os.Rename(name, newPath); err != nil {
		return err
	}
	old := exePath + ".old"
	os.Remove(old)
	if err := os.Rename(exePath, old); err != nil {
		os.Remove(newPath)
		return kerr("err_launcher_replace", err.Error())
	}
	if err := os.Rename(newPath, exePath); err != nil {
		_ = os.Rename(old, exePath)
		os.Remove(newPath)
		return kerr("err_launcher_replace", err.Error())
	}
	return nil
}

func extractExeFromZip(zipPath, dest string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return kerr("err_bad_archive", err.Error())
	}
	defer zr.Close()
	var pick *zip.File
	for _, f := range zr.File {
		n := strings.ToLower(f.Name)
		if f.FileInfo().IsDir() || !strings.HasSuffix(n, ".exe") {
			continue
		}
		if pick == nil || strings.Contains(n, "launcher") {
			pick = f
		}
	}
	if pick == nil {
		return kerr("err_no_exe_in_zip")
	}
	src, err := pick.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.Create(dest)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, io.LimitReader(src, 256<<20))
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(dest)
	}
	return err
}

// variantDecision says what to do when the installed build's GPU variant differs from
// the wanted one: "none" (nothing to do), "ask" (pref is auto) or "switch" (the user chose
// the vendor explicitly: install that build, even if it is older). The caller only asks the
// user when the change was made by hand; on start-up both mean "install the wanted build".
func variantDecision(localVariant, want, pref string) string {
	if localVariant == "" || localVariant == want {
		return "none"
	}
	if pref == "auto" {
		return "ask"
	}
	return "switch"
}

// ---------------------------------------------------------------- GPU preference

var gpuPref atomic.Value // "auto" | "nvidia" | "amd"

func init() { gpuPref.Store("auto") }

func setGPUPref(v string) {
	if v != "nvidia" && v != "amd" {
		v = "auto"
	}
	gpuPref.Store(v)
}

func getGPUPref() string { return gpuPref.Load().(string) }

// effectiveVariant: the user's choice, or the detected GPU ("amd"/"nvidia"/"" = unknown -> nvidia).
func effectiveVariant(detected string) string {
	switch p := getGPUPref(); p {
	case "nvidia", "amd":
		return p
	}
	if detected == "amd" {
		return "amd"
	}
	return "nvidia"
}

// gpuFromAdapters decides from a list of adapter descriptions / hardware ids.
// NVIDIA wins when both are present (laptops with an AMD iGPU and an NVIDIA dGPU).
func gpuFromAdapters(items []string) string {
	nv, amd := false, false
	for _, it := range items {
		u := strings.ToUpper(it)
		switch {
		case strings.Contains(u, "VEN_10DE") || strings.Contains(u, "NVIDIA") || strings.Contains(u, "GEFORCE"):
			nv = true
		case strings.Contains(u, "VEN_1002") || strings.Contains(u, "RADEON") || strings.Contains(u, "AMD"):
			amd = true
		}
	}
	switch {
	case nv:
		return "nvidia"
	case amd:
		return "amd"
	}
	return ""
}

// ---------------------------------------------------------------- optional add-ons
// NVIDIA Streamline and MFG Unlocker: each is a DLL set copied to Larp/bin/<Dir>.
// The installed version is stored in Larp/bin/<Dir>/version.txt (the DLLs carry none).

type Component struct {
	ID      string
	Name    string
	Repo    string
	Dir     string   // folder below Larp/bin
	Files   []string // DLLs to take from the archive (searched in every sub folder, copied flat)
	AssetRe *regexp.Regexp
}

var componentList = []Component{
	{ID: "streamline", Name: "NVIDIA Streamline", Repo: "NVIDIA-RTX/Streamline", Dir: "streamline",
		Files:   []string{"sl.interposer.dll", "sl.common.dll", "sl.dlss_g.dll", "sl.reflex.dll", "sl.pcl.dll"},
		AssetRe: regexp.MustCompile(`(?i)^streamline-sdk.*\.zip$`)},
	{ID: "mfg", Name: "MFG Unlocker", Repo: "dashdogy/MFG-Unlocker", Dir: "mfg",
		Files:   []string{"MFGUnlocker.dll"},
		AssetRe: regexp.MustCompile(`(?i)^mfgunlocker.*\.zip$`)},
}

const compVersionFile = "version.txt"

var compWant [2]atomic.Bool // index = position in componentList

func setCompWanted(i int, v bool) { compWant[i].Store(v) }
func getCompWanted(i int) bool    { return compWant[i].Load() }

func componentPath(larpDir string, c Component) string {
	return filepath.Join(larpDir, "bin", c.Dir)
}

func readComponentVersion(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, compVersionFile))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(string(b), "\ufeff"))
}

func componentFilesPresent(dir string, c Component) bool {
	for _, f := range c.Files {
		if st, err := os.Stat(filepath.Join(dir, f)); err != nil || st.IsDir() {
			return false
		}
	}
	return true
}

// latestComponent picks the newest non-draft, non-prerelease release that has a matching zip.
func latestComponent(rels []Release, c Component) (*Release, Version, *Asset) {
	var best *Release
	var bv Version
	var ba *Asset
	for i := range rels {
		r := &rels[i]
		if r.Draft || r.Prerelease {
			continue
		}
		v, ok := parseVersion(launcherTagRe.FindString(r.Tag))
		if !ok {
			continue
		}
		var as *Asset
		for j := range r.Assets {
			if c.AssetRe.MatchString(r.Assets[j].Name) {
				as = &r.Assets[j]
				break
			}
		}
		if as == nil {
			for j := range r.Assets { // lenient fallback: any zip that names the component
				n := strings.ToLower(r.Assets[j].Name)
				if strings.HasSuffix(n, ".zip") && strings.Contains(n, c.ID) {
					as = &r.Assets[j]
					break
				}
			}
		}
		if as == nil {
			continue
		}
		if best == nil || bv.Less(v) {
			best, bv, ba = r, v, as
		}
	}
	return best, bv, ba
}

func componentNeedsUpdate(installed string, latest Version) bool {
	if installed == "" {
		return true
	}
	iv, ok := parseVersion(launcherTagRe.FindString(installed))
	if !ok {
		return installed != latest.String()
	}
	return iv.Less(latest)
}

// zipScore ranks candidate paths of the same DLL: production x64 builds beat development/debug/x86 ones.
func zipScore(name string) int {
	p := "/" + strings.ToLower(strings.ReplaceAll(name, "\\", "/"))
	s := 0
	for _, w := range []string{"/development/", "/debug/", "/dev/"} {
		if strings.Contains(p, w) {
			s += 100
		}
	}
	if strings.Contains(p, "x86") || strings.Contains(p, "win32") {
		s += 200
	}
	if !strings.Contains(p, "x64") {
		s += 10
	}
	return s*10000 + len(p)
}

// pickZipFiles finds each wanted file anywhere in the archive (the best-ranked one per name).
func pickZipFiles(files []*zip.File, names []string) (map[string]*zip.File, []string) {
	picked := map[string]*zip.File{}
	for _, want := range names {
		for _, f := range files {
			if f.FileInfo().IsDir() {
				continue
			}
			base := path.Base(strings.ReplaceAll(f.Name, "\\", "/"))
			if !strings.EqualFold(base, want) {
				continue
			}
			if cur, ok := picked[want]; !ok || zipScore(f.Name) < zipScore(cur.Name) {
				picked[want] = f
			}
		}
	}
	var missing []string
	for _, n := range names {
		if _, ok := picked[n]; !ok {
			missing = append(missing, n)
		}
	}
	return picked, missing
}

// installComponent downloads the release zip, copies only the wanted DLLs (flat) into
// Larp/bin/<Dir> and records the version. Nothing else from the archive is kept.
func installComponent(ctx context.Context, c *http.Client, root, larpDir string, comp Component, rel *Release, a *Asset, prog Progress) error {
	tmp, err := os.CreateTemp(root, ".larp-comp-*.zip")
	if err != nil {
		return kerr("err_cannot_write_dir", root, err.Error())
	}
	name := tmp.Name()
	tmp.Close()
	defer os.Remove(name)
	if err := download(ctx, c, a, name, prog); err != nil {
		return err
	}
	zr, err := zip.OpenReader(name)
	if err != nil {
		return kerr("err_bad_archive", err.Error())
	}
	defer zr.Close()
	picked, missing := pickZipFiles(zr.File, comp.Files)
	if len(missing) > 0 {
		return kerr("err_comp_missing", strings.Join(missing, ", "))
	}
	dir := componentPath(larpDir, comp)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return kerr("err_cannot_write_dir", dir, err.Error())
	}
	var temps []string
	cleanup := func() {
		for _, t := range temps {
			os.Remove(t)
		}
	}
	for _, n := range comp.Files {
		src, err := picked[n].Open()
		if err != nil {
			cleanup()
			return kerr("err_bad_archive", err.Error())
		}
		tp := filepath.Join(dir, "."+n+".tmp")
		dst, err := os.Create(tp)
		if err != nil {
			src.Close()
			cleanup()
			return kerr("err_comp_write", n, err.Error())
		}
		temps = append(temps, tp)
		_, err = io.Copy(dst, io.LimitReader(src, 512<<20))
		src.Close()
		if cerr := dst.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			cleanup()
			return kerr("err_comp_write", n, err.Error())
		}
	}
	os.Remove(filepath.Join(dir, compVersionFile)) // not "current" while files are being swapped
	for i, n := range comp.Files {
		if err := os.Rename(temps[i], filepath.Join(dir, n)); err != nil {
			cleanup()
			return kerr("err_comp_write", n, err.Error())
		}
	}
	if err := os.WriteFile(filepath.Join(dir, compVersionFile), []byte(rel.Tag), 0o644); err != nil {
		return kerr("err_comp_write", compVersionFile, err.Error())
	}
	return nil
}

// removeComponent deletes the DLLs and the version file this launcher installed (nothing else).
func removeComponent(larpDir string, c Component) error {
	dir := componentPath(larpDir, c)
	var first error
	for _, f := range append(append([]string{}, c.Files...), compVersionFile) {
		if err := os.Remove(filepath.Join(dir, f)); err != nil && !os.IsNotExist(err) && first == nil {
			first = err
		}
	}
	_ = os.Remove(dir) // only succeeds when empty
	return first
}

// ---------------------------------------------------------------- Windows Defender exclusion state

// 0 = never asked, 1 = exclusion added by the launcher, 2 = declined / failed (do not ask again on its own).
var defenderState atomic.Int32

func setDefenderState(v int) {
	if v < 0 || v > 2 {
		v = 0
	}
	defenderState.Store(int32(v))
}
func getDefenderState() int { return int(defenderState.Load()) }
