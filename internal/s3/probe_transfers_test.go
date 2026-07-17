package s3

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/minio/minio-go/v7"
)

// Live transfer probe, run manually with YOKE_TEST_* env vars set.
func TestProbeTransfers(t *testing.T) {
	endpoint := os.Getenv("YOKE_TEST_ENDPOINT")
	if endpoint == "" {
		t.Skip("YOKE_TEST_ENDPOINT not set")
	}

	client, err := Connect(Config{
		Endpoint:  endpoint,
		AccessKey: os.Getenv("YOKE_TEST_ACCESS_KEY"),
		SecretKey: os.Getenv("YOKE_TEST_SECRET_KEY"),
		Bucket:    os.Getenv("YOKE_TEST_BUCKET"),
		Region:    "us-east-1",
	})
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	ctx := context.Background()
	dir := t.TempDir()

	cleanup := func(key string) {
		_ = client.core.Client.RemoveObject(ctx, client.bucket, key, minio.RemoveObjectOptions{})
	}
	defer cleanup("yoke-test/small.txt")
	defer cleanup("yoke-test/sub/large.bin")

	// small upload
	small := filepath.Join(dir, "small.txt")
	if err := os.WriteFile(small, []byte("hello yoke"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := client.Upload(ctx, "yoke-test/small.txt", small, nil); err != nil {
		t.Fatalf("small upload: %v", err)
	}
	t.Log("OK small upload")

	// large upload (48MB, above the 16MiB multipart threshold) with progress
	const largeSize = 48 << 20
	large := filepath.Join(dir, "large.bin")
	f, err := os.Create(large)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.CopyN(f, rand.Reader, largeSize); err != nil {
		t.Fatal(err)
	}
	f.Close()

	var uploaded int64
	if err := client.Upload(ctx, "yoke-test/sub/large.bin", large, func(n int64) { uploaded = n }); err != nil {
		t.Fatalf("large upload: %v", err)
	}
	if uploaded != largeSize {
		t.Fatalf("progress reported %d, want %d", uploaded, largeSize)
	}
	t.Logf("OK large upload, progress reached %d", uploaded)

	// download back and compare checksums
	dl := filepath.Join(dir, "large-dl.bin")
	var downloaded int64
	if err := client.Download(ctx, "yoke-test/sub/large.bin", dl, func(n int64) { downloaded = n }); err != nil {
		t.Fatalf("download: %v", err)
	}
	if got, want := fileHash(t, dl), fileHash(t, large); got != want {
		t.Fatalf("checksum mismatch: %s != %s", got, want)
	}
	t.Logf("OK download, checksums match, progress reached %d", downloaded)

	// cancel mid-download: expect an error, no leftover files
	cctx, cancel := context.WithCancel(ctx)
	cancelled := filepath.Join(dir, "cancelled.bin")
	err = client.Download(cctx, "yoke-test/sub/large.bin", cancelled, func(n int64) {
		if n > 1<<20 {
			cancel()
		}
	})
	if err == nil {
		t.Fatal("cancelled download did not error")
	}
	if _, statErr := os.Stat(cancelled); !os.IsNotExist(statErr) {
		t.Fatal("cancelled download left target file behind")
	}
	if _, statErr := os.Stat(cancelled + ".part"); !os.IsNotExist(statErr) {
		t.Fatal("cancelled download left .part file behind")
	}
	t.Logf("OK cancel: %v", err)

	// recursive listing sees both objects
	var keys []string
	if err := client.ListRecursive("yoke-test/", func(key string, size int64) error {
		keys = append(keys, key)
		return nil
	}); err != nil {
		t.Fatalf("list recursive: %v", err)
	}
	if len(keys) != 2 {
		t.Fatalf("recursive list found %v, want 2 keys", keys)
	}
	t.Logf("OK recursive list: %v", keys)
}

func fileHash(t *testing.T, path string) string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(h.Sum(nil))
}
