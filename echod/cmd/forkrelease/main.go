// Command forkrelease builds a release of this fork on top of a release of the project
// (docs/fork-releases.md; tools/fork-release.sh runs it).
//
// The fork changes only the daemon. Its release is the project release's root filesystems, the Show 8
// 2nd gen's (athena, "arm-athena") and the other Shows' ("arm": the Show 5s and the 1st gen Show 8),
// each with the fork's daemon in place of the project's, and a manifest signed with the fork's
// own key (internal/update firmwareKey), which is what the fork's devices check. The project's manifest
// is believed only with the project's signature, and the rootfs only when it hashes to what that
// manifest says.
//
//	forkrelease -base v1.6.63 -version v1.6.63.1 -daemon ../bin/echod-arm -repo owner/techo5 \
//	    -sign-key ~/.config/techo5-fork/sign.key -out ../build/fork-v1.6.63.1
//
// It writes into -out: techo5-rootfs-athena-<version>.tar.gz, techo5-rootfs-arm-<version>.tar.gz,
// echod-arm, manifest.json and manifest.json.sig, the files the release publishes.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/update"
)

const (
	projectReleases = "https://github.com/HuskerMinion/techo5/releases"
	athenaKey       = "arm-athena"
	showKey         = "arm"
	daemonPath      = "usr/local/bin/techo5"
	releasePath     = "etc/techo5-release"
)

func main() {
	base := flag.String("base", "", "the project release this one is built on, as v1.6.63")
	version := flag.String("version", "", "this release's version: the base and a fourth number, as v1.6.63.1")
	daemon := flag.String("daemon", "", "the fork's daemon, built for the Show (GOARCH=arm) and stamped with -version")
	repo := flag.String("repo", "", "the GitHub repository the release is published on, as owner/techo5")
	signKey := flag.String("sign-key", "", "the fork's signing key file (base64 ed25519 seed)")
	out := flag.String("out", "", "the directory to write the release's files into")
	notes := flag.String("notes", "", "release notes, for the manifest")
	flag.Parse()

	if *base == "" || *version == "" || *daemon == "" || *repo == "" || *signKey == "" || *out == "" {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*base, *version, *daemon, *repo, *signKey, *out, *notes); err != nil {
		log.Fatal(err)
	}
}

func run(base, version, daemon, repo, signKey, out, notes string) error {
	if err := update.ValidVersion(version); err != nil {
		return err
	}
	if !strings.HasPrefix(version, base+".") {
		return fmt.Errorf("version %s is not %s with a fourth number", version, base)
	}
	if !update.Newer(version, base) {
		return fmt.Errorf("version %s does not rank above %s", version, base)
	}
	bin, err := os.ReadFile(daemon)
	if err != nil {
		return err
	}
	if !bytes.HasPrefix(bin, []byte("\x7fELF")) || !bytes.Contains(bin, []byte(version)) {
		return fmt.Errorf("%s is not a daemon stamped %s (build it with -ldflags -X ...layout.Version=%s)", daemon, version, version)
	}
	seed, err := os.ReadFile(signKey)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}

	// The project's release, believed only with its signature.
	pm, err := projectManifest(base)
	if err != nil {
		return err
	}
	stamp := fmt.Sprintf("techo5 rootfs %s built %s, daemon echod version %s (fork of %s)\n",
		version, time.Now().UTC().Format("2006-01-02T15:04Z"), version, base)
	rootfsNames := map[string]string{}
	for key, board := range map[string]string{athenaKey: "athena", showKey: "arm"} {
		src, ok := pm.Rootfs[key]
		if !ok {
			return fmt.Errorf("project release %s carries no %s rootfs", base, key)
		}
		cached := filepath.Join(out, "project-"+filepath.Base(src.URL))
		if err := download(src, cached); err != nil {
			return err
		}
		name := "techo5-rootfs-" + board + "-" + version + ".tar.gz"
		if err := repack(cached, filepath.Join(out, name), bin, []byte(stamp)); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		rootfsNames[key] = name
	}
	if err := os.WriteFile(filepath.Join(out, "echod-arm"), bin, 0o755); err != nil {
		return err
	}

	from := "https://github.com/" + repo + "/releases/download/" + version + "/"
	m := update.Manifest{
		Version:    version,
		Binaries:   map[string]update.Binary{},
		Rootfs:     map[string]update.Binary{},
		Title:      "TECHO5 " + version,
		Notes:      notes,
		ReleaseURL: "https://github.com/" + repo + "/releases/tag/" + version,
	}
	if m.Binaries["arm"], err = measure(filepath.Join(out, "echod-arm"), from); err != nil {
		return err
	}
	for key, name := range rootfsNames {
		if m.Rootfs[key], err = measure(filepath.Join(out, name), from); err != nil {
			return err
		}
	}
	if err := m.Valid(); err != nil {
		return err
	}
	body, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	body = append(body, '\n')
	sig, err := update.Sign(body, string(seed))
	if err != nil {
		return err
	}
	if err := update.VerifyFirmwareManifest(body, []byte(sig)); err != nil {
		return fmt.Errorf("%s is not the key this daemon checks firmware against (internal/update firmwareKey): %w", signKey, err)
	}
	if err := os.WriteFile(filepath.Join(out, "manifest.json"), body, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "manifest.json.sig"), []byte(sig), 0o644); err != nil {
		return err
	}
	log.Printf("release %s written to %s", version, out)
	return nil
}

func projectManifest(base string) (update.Manifest, error) {
	var m update.Manifest
	url := projectReleases + "/download/" + base + "/manifest.json"
	body, err := fetch(url)
	if err != nil {
		return m, err
	}
	sig, err := fetch(url + ".sig")
	if err != nil {
		return m, err
	}
	if err := update.VerifyProjectManifest(body, sig); err != nil {
		return m, fmt.Errorf("%s: %w", url, err)
	}
	if err := json.Unmarshal(body, &m); err != nil {
		return m, err
	}
	if m.Version != base {
		return m, fmt.Errorf("%s says it is %s", url, m.Version)
	}
	return m, m.Valid()
}

func fetch(url string) ([]byte, error) {
	resp, err := http.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}

// download fetches b to path unless a file there already hashes to it, and checks what it got.
func download(b update.Binary, path string) error {
	if sum, n, err := hashFile(path); err == nil && sum == b.SHA256 && n == b.Size {
		return nil
	}
	log.Printf("downloading %s", b.URL)
	resp, err := http.Get(b.URL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", b.URL, resp.Status)
	}
	f, err := os.Create(path + ".part")
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, b.Size+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != b.SHA256 || n != b.Size {
		return fmt.Errorf("%s: got sha256 %s and %d bytes, the signed manifest says %s and %d", b.URL, got, n, b.SHA256, b.Size)
	}
	return os.Rename(path+".part", path)
}

// repack copies the rootfs tarball entry by entry, keeping every header as it is, with the daemon and
// the release line replaced. Both must be there: a tarball without them is not the rootfs it should be.
func repack(from, to string, daemon, stamp []byte) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	zr, err := gzip.NewReader(in)
	if err != nil {
		return err
	}
	outF, err := os.Create(to + ".part")
	if err != nil {
		return err
	}
	defer outF.Close()
	zw, _ := gzip.NewWriterLevel(outF, gzip.BestCompression)
	tr, tw := tar.NewReader(zr), tar.NewWriter(zw)
	replaced := map[string]bool{}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("%s: %w", from, err)
		}
		var body io.Reader = tr
		name := strings.TrimPrefix(h.Name, "./")
		if h.Typeflag == tar.TypeReg && (name == daemonPath || name == releasePath) {
			b := daemon
			if name == releasePath {
				b = stamp
			}
			replaced[name] = true
			h.Size, h.ModTime = int64(len(b)), time.Now()
			body = bytes.NewReader(b)
		}
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		if _, err := io.Copy(tw, body); err != nil {
			return err
		}
	}
	for _, p := range []string{daemonPath, releasePath} {
		if !replaced[p] {
			return fmt.Errorf("%s has no %s to replace", from, p)
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	if err := outF.Close(); err != nil {
		return err
	}
	return os.Rename(to+".part", to)
}

func measure(path, from string) (update.Binary, error) {
	sum, n, err := hashFile(path)
	if err != nil {
		return update.Binary{}, err
	}
	return update.Binary{URL: from + filepath.Base(path), SHA256: sum, Size: n}, nil
}

func hashFile(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), n, err
}
