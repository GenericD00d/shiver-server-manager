package plugins

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/GenericD00d/shiver-server-manager/internal/signing"
	"github.com/GenericD00d/shiver-server-manager/internal/testutil"
)

// The plugins.json built into the binary must load.
func TestBuiltInCatalog(t *testing.T) {
	c, err := NewCatalogClient("test", "", "").Catalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"shiver", "temp-share", "shiver-media-player"} {
		if _, ok := c.Find(id); !ok {
			t.Errorf("%s isn't in plugins.json", id)
		}
	}
}

func TestCatalogCheck(t *testing.T) {
	good := CatalogEntry{ID: "temp-share", Name: "T", Repo: "GenericD00d/r", Asset: `^t-(\d+\.\d+\.\d+)\.tar$`, Checksums: "{version}.json"}
	for name, mutate := range map[string]func(*CatalogEntry){
		"bad id":        func(e *CatalogEntry) { e.ID = "../x" },
		"bad repo":      func(e *CatalogEntry) { e.Repo = "GenericD00d/r/../x" },
		"other owner":   func(e *CatalogEntry) { e.Repo = "someone/r" },
		"owner prefix":  func(e *CatalogEntry) { e.Repo = "GenericD00dx/r" },
		"no group":      func(e *CatalogEntry) { e.Asset = `^t\.tar$` },
		"bad checksums": func(e *CatalogEntry) { e.Checksums = "../sums" },
	} {
		e := good
		mutate(&e)
		if err := (Catalog{Plugins: []CatalogEntry{e}}).Check(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := (Catalog{Plugins: []CatalogEntry{good, good}}).Check(); err == nil {
		t.Error("a plugin twice was accepted")
	}
	if err := (Catalog{}).Check(); err == nil {
		t.Error("an empty list was accepted")
	}
}

// testList is a plugins.json naming the two plugins fakeGitHub serves.
const testList = `{"plugins":[
	{"id":"temp-share","name":"Temp Share","repo":"GenericD00d/temp","asset":"^temp-share-([0-9.]+)\\.tar\\.gz$","checksums":"{version}.json"},
	{"id":"shiver","name":"Shiver","repo":"GenericD00d/shiver","asset":"^shiver-plugin-([0-9.]+)\\.zip$","checksums":"SHA256SUMS.txt"}]}`

// fakeGitHub serves two plugins' releases: one with a
// <version>.json checksum, one with SHA256SUMS.txt.
func fakeGitHub(t *testing.T, catalogStatus *int, archive []byte) *httptest.Server {
	testutil.UseTestSigningKey(t)
	sum := sha256.Sum256(archive)
	hexSum := hex.EncodeToString(sum[:])
	versionJSON := fmt.Sprintf(`{"version":"0.0.5","checksum":%q,"sdkVersion":2}`, hexSum)
	sums := fmt.Sprintf("%s *shiver-plugin-0.3.2.zip\n", hexSum)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/GenericD00d/temp/releases/latest":
			if *catalogStatus != 200 {
				w.WriteHeader(*catalogStatus)
				return
			}
			if r.Header.Get("Authorization") != "Bearer tok" {
				t.Errorf("no token: %q", r.Header.Get("Authorization"))
			}
			fmt.Fprintf(w, `{"tag_name":"v0.0.5","assets":[{"name":"temp-share-0.0.5.tar.gz","browser_download_url":"%[1]s/a"},{"name":"0.0.5.json","browser_download_url":"%[1]s/j"},{"name":"0.0.5.json.minisig","browser_download_url":"%[1]s/js"}]}`, srv.URL)
		case "/repos/GenericD00d/shiver/releases/latest":
			fmt.Fprintf(w, `{"tag_name":"v0.2.7","assets":[{"name":"shiver-plugin-0.3.2.zip","browser_download_url":"%[1]s/a"},{"name":"SHA256SUMS.txt","browser_download_url":"%[1]s/s"},{"name":"SHA256SUMS.txt.minisig","browser_download_url":"%[1]s/ss"}]}`, srv.URL)
		case "/a":
			w.Write(archive)
		case "/j":
			fmt.Fprint(w, versionJSON)
		case "/js":
			fmt.Fprint(w, testutil.Minisign([]byte(versionJSON)))
		case "/s":
			fmt.Fprint(w, sums)
		case "/ss":
			fmt.Fprint(w, testutil.Minisign([]byte(sums)))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func testCatalogClient(t *testing.T, srv *httptest.Server) *CatalogClient {
	dir := t.TempDir()
	tok := filepath.Join(dir, "token")
	os.WriteFile(tok, []byte("tok\n"), 0o600)
	c := NewCatalogClient("test", tok, filepath.Join(dir, "cache.json"))
	c.List, c.APIBase = []byte(testList), srv.URL
	return c
}

func TestCatalogClient(t *testing.T) {
	status := 200
	archive := []byte("the plugin")
	srv := fakeGitHub(t, &status, archive)
	c := testCatalogClient(t, srv)
	ctx := context.Background()

	cat, err := c.Catalog(ctx)
	if err != nil || len(cat.Plugins) != 2 {
		t.Fatalf("%+v %v", cat, err)
	}
	for _, id := range []string{"temp-share", "shiver"} {
		e, _ := cat.Find(id)
		rel, err := c.Latest(ctx, e)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		want := map[string]string{"temp-share": "0.0.5", "shiver": "0.3.2"}[id]
		if rel.Version != want {
			t.Fatalf("%s: version %q", id, rel.Version)
		}
		file := filepath.Join(t.TempDir(), "x")
		if err := c.Download(ctx, rel, file); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if b, _ := os.ReadFile(file); string(b) != string(archive) {
			t.Fatalf("%s: %q", id, b)
		}

		// unsigned, then signed but not with the Shiver key: refused, nothing written
		unsigned, refused := rel, filepath.Join(t.TempDir(), "y")
		unsigned.SigURL = ""
		if err := c.Download(ctx, unsigned, refused); err == nil || !strings.Contains(err.Error(), "isn't signed") {
			t.Fatalf("%s: %v", id, err)
		}
		signing.Key = signing.PublicKey
		if err := c.Download(ctx, rel, refused); err == nil || !strings.Contains(err.Error(), "not the Shiver key") {
			t.Fatalf("%s: %v", id, err)
		}
		testutil.UseTestSigningKey(t)
		if _, err := os.Stat(refused); err == nil {
			t.Fatalf("%s: a refused download was written", id)
		}
	}

	// Cached: a release still loads while GitHub is down.
	status = 500
	e, _ := cat.Find("temp-share")
	if _, err := c.Latest(ctx, e); err != nil {
		t.Fatalf("cache: %v", err)
	}
	c.CacheFile = ""
	if _, err := c.Latest(ctx, e); err == nil {
		t.Fatal("no error with GitHub down and nothing cached")
	}
	// A broken list says the plugins are unavailable.
	c.List = []byte(`{"plugins":[{"id":"x","repo":"someone/x"}]}`)
	if _, err := c.Catalog(ctx); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("%v", err)
	}
}

func TestCatalogDownloadChecksMismatch(t *testing.T) {
	status := 200
	srv := fakeGitHub(t, &status, []byte("the plugin"))
	c := testCatalogClient(t, srv)
	rel := CatalogRelease{AssetName: "temp-share-0.0.5.tar.gz", AssetURL: srv.URL + "/a", SumsName: "0.0.5.json", SumsURL: srv.URL + "/s"}
	// /s is a SHA256SUMS file, not the JSON the name promises.
	if err := c.Download(context.Background(), rel, filepath.Join(t.TempDir(), "x")); err == nil {
		t.Fatal("accepted a checksum file it couldn't read")
	}
	if _, err := checksumIn([]byte(`{"checksum":"00"}`), "1.json", "a"); err == nil {
		t.Fatal("accepted a short checksum")
	}
	if _, err := checksumIn([]byte(strings.Repeat("0", 64)+" *other\n"), "SHA256SUMS.txt", "a"); err == nil {
		t.Fatal("accepted another file's line")
	}
}

// A release cached by a manager from before signatures has no sigURL. Reading
// it would refuse the plugin as unsigned until the cache expired, so it is
// looked up again.
func TestCacheFromBeforeSignaturesIsRefetched(t *testing.T) {
	status := 200
	srv := fakeGitHub(t, &status, []byte("the plugin"))
	c := testCatalogClient(t, srv)
	old, _ := json.Marshal(catalogCache{Releases: map[string]CatalogRelease{
		"temp-share": {Tag: "v0.0.5", Version: "0.0.5", AssetURL: srv.URL + "/a", SumsURL: srv.URL + "/j", FetchedAt: time.Now()},
	}})
	os.WriteFile(c.CacheFile, old, 0o600)
	cat, err := c.Catalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	e, _ := cat.Find("temp-share")
	if r, err := c.Latest(context.Background(), e); err != nil || r.SigURL == "" {
		t.Fatalf("still the unsigned cache: %+v %v", r, err)
	}
}
