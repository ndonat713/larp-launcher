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

	p, err := makePlan(Local{}, rels, cfg)
	if err != nil || p.Kind != "full" || p.Release.Tag != "v1.1.12" || p.Asset.Name != "larp-windows-nvidia-full.zip" {
		t.Fatalf("fresh install: %+v %v", p, err)
	}
	p, _ = makePlan(Local{HasVer: true, Ver: v1111}, rels, cfg)
	if p.Kind != "update" || p.Asset.Name != "larp-windows-nvidia-update.zip" || p.Release.Tag != "v1.1.12" {
		t.Fatalf("update: %+v", p)
	}
	p, _ = makePlan(Local{HasVer: true, Ver: v1112}, rels, cfg)
	if p.Kind != "none" {
		t.Fatalf("up to date: %+v", p)
	}
	if _, err := makePlan(Local{}, []Release{{Tag: "v1.0.0", Assets: []Asset{{Name: "larp.exe"}}}}, cfg); err == nil {
		t.Fatal("expected error when no full package exists")
	}
	// launcher.json override
	cfg.FullAsset = `amd-full\.zip$`
	p, _ = makePlan(Local{}, rels, cfg)
	if p.Asset == nil || p.Asset.Name != "larp-windows-amd-full.zip" {
		t.Fatalf("regex override: %+v", p)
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
	p, err := makePlan(Local{}, rels, Config{})
	if err != nil || p.Kind != "full" {
		t.Fatalf("%+v %v", p, err)
	}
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
