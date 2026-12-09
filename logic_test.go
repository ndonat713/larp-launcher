package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const buildTxt = "LARP v1.1.11 - Windows (NVIDIA) [Stable]\r\n" +
	"Branch: main @ 0ef11a7f9bc6d7fec6b21563cac09da3394b3fbc\r\n" +
	"Shader Cache Impact from v1.1.7 / v1.1.8 / v1.1.9 / v1.1.10: NONE (0 shader files modified)\r\n" +
	"larp.exe SHA-256: F0330FEA0E6A19F5D7A4A47BD44BD1F165674FACE3D86D352C1115620F8E79EE\r\n"

func TestParseBuild(t *testing.T) {
	b := parseBuild(buildTxt)
	if !b.HasVersion || b.Version.String() != "v1.1.11" {
		t.Fatalf("version: %+v", b)
	}
	if b.Commit != "0ef11a7f9bc6d7fec6b21563cac09da3394b3fbc" {
		t.Fatalf("commit %q", b.Commit)
	}
	if b.Shader != "NONE (0 shader files modified)" {
		t.Fatalf("shader %q", b.Shader)
	}
	if b.Title != "LARP v1.1.11 - Windows (NVIDIA) [Stable]" {
		t.Fatalf("title %q", b.Title)
	}
}

func TestVersions(t *testing.T) {
	for _, s := range []string{"v1.1.11", "1.1.11", "v1.2.0-nvidia"} {
		if _, ok := parseVersion(s); !ok {
			t.Errorf("should parse %q", s)
		}
	}
	for _, s := range []string{"v2026.12.05-enhanced-v5", "v1c2a608-stock-original", "latest", ""} {
		if _, ok := parseVersion(s); ok {
			t.Errorf("should not parse %q", s)
		}
	}
	a, _ := parseVersion("v1.1.9")
	b, _ := parseVersion("v1.1.11")
	if !a.Less(b) || b.Less(a) || a.Less(a) {
		t.Error("compare broken (1.1.9 vs 1.1.11)")
	}
}

func testReleases() []Release {
	return []Release{
		{Tag: "v2026.12.05-enhanced-v5", Name: "Enhanced v5", Assets: []Asset{{Name: "larp.exe"}}},
		{Tag: "v1.0.7-amd-test.2", Name: "[AMD Test]", Prerelease: true, Assets: []Asset{{Name: "larp-full.zip"}}},
		{Tag: "v1.1.11", Name: "larp v1.1.11 [NVIDIA / Stable]", Assets: []Asset{
			{Name: "larp-windows-nvidia-full.zip"}, {Name: "larp-windows-nvidia-update.zip"}}},
		{Tag: "v1.1.11", Name: "real names", Assets: []Asset{{Name: "larp-v1.1.11-windows-nvidia-UPDATE.zip"}, {Name: "larp-v1.1.11-windows-nvidia-FULL.zip"}}},
		{Tag: "v1.1.12", Name: "larp v1.1.12 [NVIDIA / Stable]", Assets: []Asset{
			{Name: "larp-linux-full.zip"}, {Name: "larp-windows-nvidia-update.zip"},
			{Name: "larp-windows-nvidia-full.zip"}, {Name: "larp-windows-amd-full.zip"}}},
	}
}

func TestPlan(t *testing.T) {
	cfg := Config{Repo: defaultRepo}
	rels := testReleases()
	v1111, _ := parseVersion("v1.1.11")
	v1112, _ := parseVersion("v1.1.12")

	ps, err := makePlans(Local{}, rels, cfg)
	if err != nil || len(ps) != 1 || ps[0].Kind != "full" || ps[0].Release.Tag != "v1.1.12" || ps[0].Asset.Name != "larp-windows-nvidia-full.zip" {
		t.Fatalf("fresh install: %+v %v", ps, err)
	}
	ps, _ = makePlans(Local{HasVer: true, Ver: v1111}, rels, cfg)
	if len(ps) != 1 || ps[0].Kind != "update" || ps[0].Asset.Name != "larp-windows-nvidia-update.zip" || ps[0].Release.Tag != "v1.1.12" {
		t.Fatalf("update: %+v", ps)
	}
	if ps, _ = makePlans(Local{HasVer: true, Ver: v1112}, rels, cfg); len(ps) != 0 {
		t.Fatalf("up to date: %+v", ps)
	}
	if _, err := makePlans(Local{}, []Release{{Tag: "v1.0.0", Assets: []Asset{{Name: "larp.exe"}}}}, cfg); err == nil {
		t.Fatal("expected error when no full package exists")
	}
	cfg.FullAsset = `amd-full\.zip$`
	ps, _ = makePlans(Local{}, rels, cfg)
	if len(ps) != 1 || ps[0].Asset == nil || ps[0].Asset.Name != "larp-windows-amd-full.zip" {
		t.Fatalf("regex override: %+v", ps)
	}
}

func TestStepwiseUpdates(t *testing.T) {
	mk := func(tag string) Release {
		return Release{Tag: tag, Assets: []Asset{{Name: "larp-" + tag + "-windows-nvidia-FULL.zip"}, {Name: "larp-" + tag + "-windows-nvidia-UPDATE.zip"}}}
	}
	// deliberately unordered, with a duplicate, a gap (no v1.1.9), a pre-release and a release without update asset
	rels := []Release{mk("v1.1.12"), mk("v1.1.8"), mk("v1.1.11"), mk("v1.1.10"), mk("v1.1.10"),
		{Tag: "v1.1.13", Assets: []Asset{{Name: "larp-v1.1.13-windows-nvidia-FULL.zip"}}},
		{Tag: "v1.1.14", Prerelease: true, Assets: []Asset{{Name: "x-UPDATE.zip"}}}}
	cur, _ := parseVersion("v1.1.8")
	ps, err := makePlans(Local{HasVer: true, Ver: cur}, rels, Config{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range ps {
		got = append(got, p.Version.String()+":"+p.Asset.Name)
	}
	want := []string{
		"v1.1.10:larp-v1.1.10-windows-nvidia-UPDATE.zip",
		"v1.1.11:larp-v1.1.11-windows-nvidia-UPDATE.zip",
		"v1.1.12:larp-v1.1.12-windows-nvidia-UPDATE.zip",
		"v1.1.13:larp-v1.1.13-windows-nvidia-FULL.zip", // no update package -> FULL fallback
	}
	if len(got) != len(want) {
		t.Fatalf("steps: %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("step %d: %s want %s", i, got[i], want[i])
		}
	}
	for i, p := range ps {
		if p.Fallback != (i == 3) {
			t.Fatalf("step %d Fallback=%v", i, p.Fallback)
		}
	}
	// from the middle
	cur, _ = parseVersion("v1.1.11")
	ps, _ = makePlans(Local{HasVer: true, Ver: cur}, rels, Config{})
	if len(ps) != 2 || ps[0].Version.String() != "v1.1.12" {
		t.Fatalf("from 1.1.11: %+v", ps)
	}
}

func makeZip(t *testing.T, files map[string]string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "x.zip")
	f, _ := os.Create(p)
	zw := zip.NewWriter(f)
	for n, c := range files {
		w, _ := zw.Create(n)
		w.Write([]byte(c))
	}
	zw.Close()
	f.Close()
	return p
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestExtractLayouts(t *testing.T) {
	// zip with top-level Larp/ folder
	dir := t.TempDir()
	z := makeZip(t, map[string]string{"Larp/BUILD.txt": buildTxt, "Larp/bin/a.dll": "A", "Larp/larp.exe": "EXE"})
	if err := extractZip(z, dir, nil); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(dir, "Larp", "bin", "a.dll")) != "A" || read(t, filepath.Join(dir, "Larp", "larp.exe")) != "EXE" {
		t.Fatal("prefixed layout wrong")
	}
	// flat zip
	dir = t.TempDir()
	z = makeZip(t, map[string]string{"BUILD.txt": buildTxt, "bin/a.dll": "A"})
	if err := extractZip(z, dir, nil); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(dir, "Larp", "bin", "a.dll")) != "A" {
		t.Fatal("flat layout wrong")
	}
	// overwrite on update + game-dir.txt preserved
	if err := writeGameDir(filepath.Join(dir, "Larp"), `D:\Games\GTA6`); err != nil {
		t.Fatal(err)
	}
	z = makeZip(t, map[string]string{"bin/a.dll": "A2", "game-dir.txt": "SHOULD NOT WIN"})
	if err := extractZip(z, dir, nil); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(dir, "Larp", "bin", "a.dll")) != "A2" {
		t.Fatal("file not overwritten")
	}
	if got := readGameDir(filepath.Join(dir, "Larp")); got != `D:\Games\GTA6` {
		t.Fatalf("game-dir.txt overwritten: %q", got)
	}
}

func TestZipSlip(t *testing.T) {
	for _, name := range []string{"../evil.txt", "Larp/../../evil.txt", "..\\evil.txt", "C:/evil.txt", "/abs/evil.txt"} {
		dir := t.TempDir()
		z := makeZip(t, map[string]string{name: "x", "Larp/ok.txt": "ok"})
		if err := extractZip(z, dir, nil); err == nil {
			t.Errorf("%q accepted", name)
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "evil.txt")); err == nil {
			t.Errorf("%q escaped", name)
		}
	}
}

func TestGameDirFile(t *testing.T) {
	larp := filepath.Join(t.TempDir(), "Larp")
	if readGameDir(larp) != "" {
		t.Fatal("expected empty")
	}
	if err := ensureGameDirFile(larp); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(gameDirFile(larp)); err != nil {
		t.Fatal("not created")
	}
	os.WriteFile(gameDirFile(larp), []byte("\ufeffE:\\Game\r\nignored"), 0o644)
	if readGameDir(larp) != `E:\Game` {
		t.Fatalf("got %q", readGameDir(larp))
	}
}

func TestInstallEndToEnd(t *testing.T) {
	zipPath := makeZip(t, map[string]string{"Larp/BUILD.txt": "LARP v1.1.12 - Windows (NVIDIA) [Stable]\n", "Larp/larp.exe": "EXE"})
	data, _ := os.ReadFile(zipPath)
	sum := sha256.Sum256(data)

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/releases":
			json.NewEncoder(w).Encode([]Release{{Tag: "v1.1.12", Name: "x", Assets: []Asset{
				{Name: "larp-full.zip", Size: int64(len(data)), URL: srv.URL + "/dl/full.zip", Digest: "sha256:" + hex.EncodeToString(sum[:])},
			}}})
		case "/dl/full.zip":
			w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	apiBase = srv.URL
	defer func() { apiBase = "https://api.github.com" }()

	ctx := context.Background()
	rels, err := fetchReleases(ctx, srv.Client(), "o/r")
	if err != nil {
		t.Fatal(err)
	}
	ps, err := makePlans(Local{}, rels, Config{})
	if err != nil || len(ps) != 1 || ps[0].Kind != "full" {
		t.Fatalf("%+v %v", ps, err)
	}
	p := ps[0]
	dir := t.TempDir()
	var phases []string
	var last int64
	err = installPlan(ctx, srv.Client(), dir, p, func(s string) { phases = append(phases, s) }, func(d, tot int64) { last = d })
	if err != nil {
		t.Fatal(err)
	}
	if len(phases) != 2 || phases[0] != "download" || phases[1] != "extract" || last == 0 {
		t.Fatalf("phases %v last %d", phases, last)
	}
	l := readLocal(filepath.Join(dir, "Larp"))
	if !l.HasVer || l.Ver.String() != "v1.1.12" {
		t.Fatalf("local after install: %+v", l)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, ".larp-download-*")); len(m) != 0 {
		t.Fatal("temp download left behind")
	}

	// corrupt digest must fail
	p.Asset.Digest = "sha256:" + hex.EncodeToString(make([]byte, 32))
	if err := installPlan(ctx, srv.Client(), t.TempDir(), p, func(string) {}, nil); err == nil {
		t.Fatal("bad checksum accepted")
	}
}

func TestRealAssetNames(t *testing.T) {
	r := Release{Tag: "v1.1.11", Assets: []Asset{{Name: "larp-v1.1.11-windows-nvidia-UPDATE.zip"}, {Name: "larp-v1.1.11-windows-nvidia-FULL.zip"}}}
	if a := chooseAsset(r, "full", Config{}); a == nil || a.Name != "larp-v1.1.11-windows-nvidia-FULL.zip" {
		t.Fatalf("full: %+v", a)
	}
	if a := chooseAsset(r, "update", Config{}); a == nil || a.Name != "larp-v1.1.11-windows-nvidia-UPDATE.zip" {
		t.Fatalf("update: %+v", a)
	}
}

func TestTransformCmd(t *testing.T) {
	in := "@echo off\r\npowershell -NoProfile -ExecutionPolicy Bypass -File \"%~dp0bin\\launch.ps1\" -SeriesS %*\r\npause\r\n"
	got := transformCmd(in, true, true)
	if got != in {
		t.Fatalf("skip+debug must be unchanged: %q", got)
	}
	got = transformCmd(in, true, false)
	want := "@echo off\r\npowershell -NoProfile -ExecutionPolicy Bypass -File \"%~dp0bin\\launch.ps1\" -SeriesS %*\r\n"
	if got != want {
		t.Fatalf("no debug: %q", got)
	}
	got = transformCmd(in, false, true)
	want = "@echo off\r\npowershell -NoProfile -ExecutionPolicy Bypass -File \"%~dp0bin\\launch.ps1\" -SeriesS -Intro %*\r\npause\r\n"
	if got != want {
		t.Fatalf("intro: %q", got)
	}
	// no %*, LF only, already has -Intro, inline pause
	if g := transformCmd("powershell -File x\\launch.ps1 & pause", false, false); g != "powershell -File x\\launch.ps1 -Intro" {
		t.Fatalf("inline: %q", g)
	}
	if g := transformCmd("powershell -File launch.ps1 -Intro %*", false, true); g != "powershell -File launch.ps1 -Intro %*" {
		t.Fatalf("dup intro: %q", g)
	}
}

func TestFindSeriesCmd(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "Series-X.cmd"), []byte("x"), 0o644)
	if filepath.Base(findSeriesCmd(d, "X")) != "Series-X.cmd" || findSeriesCmd(d, "S") != "" {
		t.Fatal("findSeriesCmd")
	}
}

func TestLauncherUpdate(t *testing.T) {
	zp := makeZip(t, map[string]string{"readme.txt": "r", "LarpLauncher.exe": "NEWEXE"})
	zdata, _ := os.ReadFile(zp)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/z" {
			w.Write(zdata)
		} else {
			w.Write([]byte("RAWEXE"))
		}
	}))
	defer srv.Close()

	rels := []Release{
		{Tag: "v1.0.0", Assets: []Asset{{Name: "LarpLauncher.zip"}}},
		{Tag: "launcher-v1.2.0", Assets: []Asset{{Name: "LarpLauncher.zip"}}},
		{Tag: "v9.9.9", Prerelease: true, Assets: []Asset{{Name: "LarpLauncher.zip"}}},
		{Tag: "v1.3.0", Assets: []Asset{{Name: "larp-v1.3.0-windows-nvidia-FULL.zip"}}},
	}
	r, v, a := latestLauncher(rels)
	if r == nil || v.String() != "v1.2.0" || a == nil {
		t.Fatalf("latestLauncher: %v %v", r, v)
	}

	for _, c := range []struct{ name, path, want string }{{"LarpLauncher.zip", "/z", "NEWEXE"}, {"LarpLauncher.exe", "/e", "RAWEXE"}} {
		dir := t.TempDir()
		exe := filepath.Join(dir, "LarpLauncher.exe")
		os.WriteFile(exe, []byte("OLD"), 0o644)
		as := &Asset{Name: c.name, URL: srv.URL + c.path}
		if err := installLauncherUpdate(context.Background(), srv.Client(), exe, as, nil); err != nil {
			t.Fatal(err)
		}
		if read(t, exe) != c.want || read(t, exe+".old") != "OLD" {
			t.Fatalf("swap wrong for %s", c.name)
		}
	}
}

func TestExtractWrapperFolders(t *testing.T) {
	cases := map[string]map[string]string{
		"package folder":   {"larp-v1.1.12-windows-nvidia-UPDATE/BUILD.txt": "B", "larp-v1.1.12-windows-nvidia-UPDATE/bin/a.dll": "A"},
		"nested Larp":      {"Larp/Larp/BUILD.txt": "B", "Larp/Larp/bin/a.dll": "A"},
		"wrapper + Larp":   {"pkg-larp-update/Larp/BUILD.txt": "B", "pkg-larp-update/Larp/bin/a.dll": "A"},
		"plain Larp":       {"Larp/BUILD.txt": "B", "Larp/bin/a.dll": "A"},
		"flat":             {"BUILD.txt": "B", "bin/a.dll": "A"},
		"bin only":         {"bin/a.dll": "A"},
		"Larp + root junk": {"Larp/BUILD.txt": "B", "Larp/bin/a.dll": "A", "README.txt": "r", "series-x.cmd": "c"},
	}
	for name, files := range cases {
		dir := t.TempDir()
		if err := extractZip(makeZip(t, files), dir, nil); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if read(t, filepath.Join(dir, "Larp", "bin", "a.dll")) != "A" {
			t.Errorf("%s: a.dll not at Larp/bin", name)
		}
		if _, err := os.Stat(filepath.Join(dir, "Larp", "Larp")); err == nil {
			t.Errorf("%s: nested Larp/Larp created", name)
		}
		ents, _ := os.ReadDir(filepath.Join(dir, "Larp"))
		for _, e := range ents {
			if e.IsDir() && e.Name() != "bin" {
				t.Errorf("%s: unexpected folder %s inside Larp", name, e.Name())
			}
		}
	}
}

func TestRootJunkIgnored(t *testing.T) {
	dir := t.TempDir()
	z := makeZip(t, map[string]string{"Larp/BUILD.txt": "B", "Larp/bin/a.dll": "A", "README.txt": "r"})
	if err := extractZip(z, dir, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "README.txt")); err == nil {
		t.Fatal("root file outside Larp/ was extracted")
	}
	if _, err := os.Stat(filepath.Join(dir, "Larp", "README.txt")); err == nil {
		t.Fatal("root file ended up inside Larp/")
	}
}

func readFileT(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestRepoFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/"+legacyRepo+"/releases" {
			json.NewEncoder(w).Encode([]Release{{Tag: "v1.0.0"}})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	apiBase = srv.URL
	defer func() { apiBase = "https://api.github.com" }()
	if defaultRepo != "larpcity/larp" {
		t.Fatal("default repo must be the new owner")
	}
	rels, err := fetchReleasesFor(context.Background(), srv.Client(), Config{Repo: defaultRepo})
	if err != nil || len(rels) != 1 {
		t.Fatalf("fallback to legacy repo failed: %v %v", rels, err)
	}
	// a custom repo is not silently replaced
	if _, err := fetchReleasesFor(context.Background(), srv.Client(), Config{Repo: "someone/else"}); err == nil {
		t.Fatal("custom repo must not fall back")
	}
}

func TestGPUVariants(t *testing.T) {
	mk := func(tag string, names ...string) Release {
		r := Release{Tag: tag}
		for _, n := range names {
			r.Assets = append(r.Assets, Asset{Name: n})
		}
		return r
	}
	rels := []Release{
		mk("v1.2.0", "larp-v1.2.0-windows-FULL.zip", "larp-v1.2.0-windows-UPDATE.zip"), // no AMD build
		mk("v1.2.1", "larp-v1.2.1-windows-FULL.zip", "larp-v1.2.1-windows-UPDATE.zip",
			"larp-v1.2.1-windows-amd-FULL.zip", "larp-v1.2.1-windows-amd-UPDATE.zip"),
		mk("v1.2.2", "larp-v1.2.2-windows-nvidia-FULL.zip", "larp-v1.2.2-windows-nvidia-UPDATE.zip",
			"larp-v1.2.2-windows-amd-FULL.zip", "larp-v1.2.2-windows-amd-UPDATE.zip"),
		mk("v1.2.3", "larp-v1.2.3-windows-FULL.zip", "larp-v1.2.3-windows-UPDATE.zip"), // NVIDIA only again
	}
	nv, amd := Config{Variant: "nvidia"}, Config{Variant: "amd"}

	// fresh installs
	ps, err := makePlans(Local{}, rels, nv)
	if err != nil || ps[0].Version.String() != "v1.2.3" || ps[0].Asset.Name != "larp-v1.2.3-windows-FULL.zip" || ps[0].Variant != "nvidia" {
		t.Fatalf("nvidia fresh: %+v %v", ps, err)
	}
	ps, err = makePlans(Local{}, rels, amd)
	if err != nil || ps[0].Version.String() != "v1.2.2" || ps[0].Asset.Name != "larp-v1.2.2-windows-amd-FULL.zip" || ps[0].Variant != "amd" {
		t.Fatalf("amd fresh must use the newest release that has an AMD build: %+v %v", ps, err)
	}
	// updates, step by step; AMD skips versions without an AMD package
	cur, _ := parseVersion("v1.2.0")
	ps, _ = makePlans(Local{HasVer: true, Ver: cur}, rels, amd)
	if len(ps) != 2 || ps[0].Asset.Name != "larp-v1.2.1-windows-amd-UPDATE.zip" || ps[1].Asset.Name != "larp-v1.2.2-windows-amd-UPDATE.zip" {
		t.Fatalf("amd updates: %+v", ps)
	}
	ps, _ = makePlans(Local{HasVer: true, Ver: cur}, rels, nv)
	want := []string{"larp-v1.2.1-windows-UPDATE.zip", "larp-v1.2.2-windows-nvidia-UPDATE.zip", "larp-v1.2.3-windows-UPDATE.zip"}
	if len(ps) != 3 {
		t.Fatalf("nvidia updates: %+v", ps)
	}
	for i := range want {
		if ps[i].Asset.Name != want[i] {
			t.Fatalf("nvidia step %d: %s", i, ps[i].Asset.Name)
		}
	}
	// AMD user with no AMD FULL package anywhere
	if _, err := makePlans(Local{}, rels[:1], amd); err == nil || err.Error() != "No AMD FULL package found in the GitHub releases" {
		t.Fatalf("amd without packages: %v", err)
	}
	// regex override for AMD
	c := Config{Variant: "amd", FullAssetAmd: `amd-FULL\.zip$`}
	if a := chooseAsset(rels[2], "full", c); a == nil || a.Name != "larp-v1.2.2-windows-amd-FULL.zip" {
		t.Fatalf("amd regex: %+v", a)
	}
}

func TestLocalVariant(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "BUILD.txt"), []byte("LARP v1.2.1 - Windows (AMD) [Stable]\n"), 0o644)
	if l := readLocal(d); l.Variant != "amd" || l.Ver.String() != "v1.2.1" {
		t.Fatalf("from BUILD.txt: %+v", l)
	}
	d = t.TempDir()
	os.WriteFile(filepath.Join(d, "BUILD.txt"), []byte("LARP v1.1.11 - Windows (NVIDIA) [Stable]\n"), 0o644)
	if l := readLocal(d); l.Variant != "nvidia" {
		t.Fatalf("nvidia title: %+v", l)
	}
	d = t.TempDir()
	os.WriteFile(filepath.Join(d, ".launcher-version"), []byte("v1.2.2|amd"), 0o644)
	if l := readLocal(d); l.Variant != "amd" || l.Ver.String() != "v1.2.2" || !l.HasVer {
		t.Fatalf("from marker: %+v", l)
	}
	d = t.TempDir()
	os.WriteFile(filepath.Join(d, ".launcher-version"), []byte("v1.2.2"), 0o644) // old marker format
	if l := readLocal(d); l.Variant != "" || l.Ver.String() != "v1.2.2" {
		t.Fatalf("old marker: %+v", l)
	}
}

func TestGPUDetection(t *testing.T) {
	cases := []struct {
		items []string
		want  string
	}{
		{[]string{"PCI\\VEN_10DE&DEV_2684", "NVIDIA GeForce RTX 4090"}, "nvidia"},
		{[]string{"PCI\\VEN_1002&DEV_744C", "AMD Radeon RX 7900 XTX"}, "amd"},
		{[]string{"PCI\\VEN_1002&DEV_1638", "AMD Radeon(TM) Graphics", "PCI\\VEN_10DE&DEV_2520", "NVIDIA GeForce RTX 3060 Laptop GPU"}, "nvidia"},
		{[]string{"PCI\\VEN_8086&DEV_9A49", "Intel(R) Iris(R) Xe Graphics"}, ""},
		{nil, ""},
	}
	for _, c := range cases {
		if got := gpuFromAdapters(c.items); got != c.want {
			t.Errorf("%v: got %q want %q", c.items, got, c.want)
		}
	}
	defer setGPUPref("auto")
	setGPUPref("auto")
	if effectiveVariant("amd") != "amd" || effectiveVariant("nvidia") != "nvidia" || effectiveVariant("") != "nvidia" {
		t.Fatal("auto")
	}
	setGPUPref("amd")
	if effectiveVariant("nvidia") != "amd" {
		t.Fatal("manual amd")
	}
	setGPUPref("nvidia")
	if effectiveVariant("amd") != "nvidia" {
		t.Fatal("manual nvidia")
	}
	setGPUPref("junk")
	if getGPUPref() != "auto" {
		t.Fatal("junk pref")
	}
}

func TestVariantDecision(t *testing.T) {
	cases := []struct{ local, want, pref, out string }{
		{"", "amd", "auto", "none"},
		{"amd", "amd", "auto", "none"},
		{"nvidia", "amd", "auto", "ask"},
		{"nvidia", "amd", "amd", "switch"}, // explicit choice: switch, even to an older build
		{"amd", "nvidia", "nvidia", "switch"},
	}
	for _, c := range cases {
		if got := variantDecision(c.local, c.want, c.pref); got != c.out {
			t.Errorf("%+v: got %s", c, got)
		}
	}
}

func TestSwitchToOlderAmdBuild(t *testing.T) {
	// installed: NVIDIA v1.2.3 (newest). AMD only exists up to v1.2.1. A switch must install the
	// AMD v1.2.1 FULL package although it is older than the installed version.
	rels := []Release{
		{Tag: "v1.2.1", Assets: []Asset{{Name: "larp-v1.2.1-windows-amd-FULL.zip"}, {Name: "larp-v1.2.1-windows-amd-UPDATE.zip"}}},
		{Tag: "v1.2.3", Assets: []Asset{{Name: "larp-v1.2.3-windows-FULL.zip"}, {Name: "larp-v1.2.3-windows-UPDATE.zip"}}},
	}
	ps, err := makePlans(Local{}, rels, Config{Variant: "amd"}) // pipeline passes Local{} on "switch"
	if err != nil || len(ps) != 1 || ps[0].Kind != "full" || ps[0].Version.String() != "v1.2.1" || ps[0].Variant != "amd" {
		t.Fatalf("%+v %v", ps, err)
	}
}

func TestConfigDefaults(t *testing.T) {
	c := loadConfig(t.TempDir())
	if c.Repo != "larpcity/larp" || c.LauncherRepo != "ndonat713/larp-launcher" {
		t.Fatalf("defaults: %+v", c)
	}
	if launcherVersion != "1.1.4" {
		t.Fatalf("launcher version %s", launcherVersion)
	}
}

func TestComponents(t *testing.T) {
	sl, mfg := componentList[0], componentList[1]
	rels := []Release{
		{Tag: "v2.14.15", Assets: []Asset{{Name: "streamline-sdk-v2.14.15.zip"}}},
		{Tag: "v2.14.16", Assets: []Asset{{Name: "streamline-sdk-v2.14.16.zip"}, {Name: "other.txt"}}},
		{Tag: "v2.15.0", Prerelease: true, Assets: []Asset{{Name: "streamline-sdk-v2.15.0.zip"}}},
		{Tag: "v9.0.0", Assets: []Asset{{Name: "notes.txt"}}},
	}
	r, v, a := latestComponent(rels, sl)
	if r == nil || v.String() != "v2.14.16" || a.Name != "streamline-sdk-v2.14.16.zip" {
		t.Fatalf("latestComponent: %v %v %v", r, v, a)
	}
	if r, _, _ := latestComponent([]Release{{Tag: "v1.7.3", Assets: []Asset{{Name: "MFGUnlocker-v1.7.3.zip"}}}}, mfg); r == nil {
		t.Fatal("mfg asset not found")
	}
	if !componentNeedsUpdate("", v) || !componentNeedsUpdate("v2.14.15", v) || componentNeedsUpdate("v2.14.16", v) || componentNeedsUpdate("v3.0.0", v) {
		t.Fatal("componentNeedsUpdate")
	}

	// DLLs sit in nested folders; production x64 must win over development / x86; the rest is ignored.
	files := map[string]string{
		"streamline-sdk-v2.14.16/bin/x64/sl.interposer.dll":             "I",
		"streamline-sdk-v2.14.16/bin/x64/sl.common.dll":                 "C",
		"streamline-sdk-v2.14.16/bin/x64/sl.dlss_g.dll":                 "G",
		"streamline-sdk-v2.14.16/bin/x64/sl.reflex.dll":                 "R",
		"streamline-sdk-v2.14.16/bin/x64/sl.pcl.dll":                    "P",
		"streamline-sdk-v2.14.16/bin/x64/development/sl.interposer.dll": "DEV",
		"streamline-sdk-v2.14.16/bin/x64/sl.dlss.dll":                   "X",
		"streamline-sdk-v2.14.16/lib/x64/sl.interposer.lib":             "LIB",
		"streamline-sdk-v2.14.16/README.md":                             "readme",
	}
	zp := makeZip(t, files)
	zdata, _ := os.ReadFile(zp)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(zdata) }))
	defer srv.Close()
	root := t.TempDir()
	larp := filepath.Join(root, "Larp")
	rel := &Release{Tag: "v2.14.16"}
	as := &Asset{Name: "streamline-sdk-v2.14.16.zip", URL: srv.URL}
	if err := installComponent(context.Background(), srv.Client(), root, larp, sl, rel, as, nil); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(larp, "bin", "streamline")
	if read(t, filepath.Join(dir, "sl.interposer.dll")) != "I" || read(t, filepath.Join(dir, "sl.pcl.dll")) != "P" {
		t.Fatal("wrong DLL picked")
	}
	ents, _ := os.ReadDir(dir)
	if len(ents) != 6 { // 5 DLLs + version.txt, no sub folders, no leftovers
		t.Fatalf("unexpected content: %v", ents)
	}
	if readComponentVersion(dir) != "v2.14.16" || !componentFilesPresent(dir, sl) {
		t.Fatal("version marker / presence")
	}
	if left, _ := filepath.Glob(filepath.Join(root, ".larp-comp-*")); len(left) != 0 {
		t.Fatal("temp zip left behind")
	}

	// A missing DLL is an error and keeps the old version marker untouched.
	zp2 := makeZip(t, map[string]string{"x/sl.interposer.dll": "I"})
	z2, _ := os.ReadFile(zp2)
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(z2) }))
	defer srv2.Close()
	err := installComponent(context.Background(), srv2.Client(), root, larp, sl, &Release{Tag: "v9.9.9"}, &Asset{Name: "streamline-sdk.zip", URL: srv2.URL}, nil)
	if err == nil || !strings.Contains(err.Error(), "sl.common.dll") || readComponentVersion(dir) != "v2.14.16" {
		t.Fatalf("missing files must fail cleanly: %v", err)
	}

	// MFG: single DLL into Larp/bin/mfg.
	zp3 := makeZip(t, map[string]string{"MFGUnlocker-v1.7.3/MFGUnlocker.dll": "M", "LICENSE": "l"})
	z3, _ := os.ReadFile(zp3)
	srv3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(z3) }))
	defer srv3.Close()
	if err := installComponent(context.Background(), srv3.Client(), root, larp, mfg, &Release{Tag: "v1.7.3"}, &Asset{Name: "MFGUnlocker-v1.7.3.zip", URL: srv3.URL}, nil); err != nil {
		t.Fatal(err)
	}
	md := filepath.Join(larp, "bin", "mfg")
	if read(t, filepath.Join(md, "MFGUnlocker.dll")) != "M" || readComponentVersion(md) != "v1.7.3" {
		t.Fatal("mfg install")
	}

	// Removal deletes only our files and the empty folder.
	os.WriteFile(filepath.Join(dir, "keep.txt"), []byte("k"), 0o644)
	if err := removeComponent(larp, sl); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "keep.txt")); err != nil {
		t.Fatal("foreign file must stay")
	}
	if componentFilesPresent(dir, sl) || readComponentVersion(dir) != "" {
		t.Fatal("files not removed")
	}
	if err := removeComponent(larp, mfg); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(md); err == nil {
		t.Fatal("empty folder should be removed")
	}
}

// v1.3.0 of larpcity/larp: the release NAME mentions Linux, the assets use the new naming.
func TestRelease130(t *testing.T) {
	rels := []Release{
		{Tag: "v1.3.0", Name: "LarpCity v1.3.0 - NVIDIA, AMD and Linux", Assets: []Asset{
			{Name: "larp-v1.3.0-windows-FULL.zip"}, {Name: "larp-v1.3.0-windows-UPDATE.zip"},
			{Name: "larp-v1.3.0-amd-windows-amd-FULL.zip"}, {Name: "larp-v1.3.0-amd-windows-amd-UPDATE.zip"},
			{Name: "larp-v1.3.0-linux-linux-FULL.zip"}, {Name: "larp-v1.3.0-linux-linux-UPDATE.zip"},
			{Name: "larp.exe"}}},
		{Tag: "v1.2.2", Name: "LARP v1.2.2", Assets: []Asset{{Name: "larp-v1.2.2-windows-FULL.zip"}, {Name: "larp-v1.2.2-windows-UPDATE.zip"}}},
		{Tag: "v1.2.6-linux-rc.2", Name: "linux rc", Assets: []Asset{{Name: "larp-v1.2.6-linux-FULL.zip"}}},
	}
	for _, c := range []struct{ variant, full, upd string }{
		{"nvidia", "larp-v1.3.0-windows-FULL.zip", "larp-v1.3.0-windows-UPDATE.zip"},
		{"amd", "larp-v1.3.0-amd-windows-amd-FULL.zip", "larp-v1.3.0-amd-windows-amd-UPDATE.zip"},
	} {
		cfg := Config{Variant: c.variant}
		r, v := pickLatest(rels, cfg, "any")
		if r == nil || v.String() != "v1.3.0" {
			t.Fatalf("%s: latest = %v %v", c.variant, r, v)
		}
		if a := chooseAsset(*r, "full", cfg); a == nil || a.Name != c.full {
			t.Fatalf("%s: full asset %v", c.variant, a)
		}
		if a := chooseAsset(*r, "update", cfg); a == nil || a.Name != c.upd {
			t.Fatalf("%s: update asset %v", c.variant, a)
		}
	}
	// 1.2.2 -> 1.3.0 is found as an update step for NVIDIA.
	l := Local{Ver: Version{1, 2, 2}, HasVer: true, Variant: "nvidia"}
	plans, err := makePlans(l, rels, Config{Variant: "nvidia"})
	if err != nil || len(plans) != 1 || plans[0].Version.String() != "v1.3.0" || plans[0].Kind != "update" {
		t.Fatalf("plans: %v %v", plans, err)
	}
}
