package s3

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Live manage-operations probe, run manually with YOKE_TEST_* env vars.
func TestProbeManage(t *testing.T) {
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
	const root = "yoke-manage-test/"
	defer client.DeletePrefix(ctx, root, nil) // safety net

	// create folder placeholder
	if err := client.CreateFolder(ctx, root+"sub/"); err != nil {
		t.Fatalf("create folder: %v", err)
	}
	t.Log("OK create folder")

	// upload a few files
	dir := t.TempDir()
	local := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(local, []byte("yoke manage probe"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{root + "a.txt", root + "b.txt", root + "sub/c.txt"} {
		if err := client.Upload(ctx, key, local, nil); err != nil {
			t.Fatalf("upload %s: %v", key, err)
		}
	}

	// rename
	if err := client.Rename(ctx, root+"a.txt", root+"renamed.txt"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if _, err := client.Stat(ctx, root+"renamed.txt"); err != nil {
		t.Fatalf("renamed object missing: %v", err)
	}
	if _, err := client.Stat(ctx, root+"a.txt"); err == nil {
		t.Fatal("old object still exists after rename")
	}
	t.Log("OK rename")

	// presigned link actually downloads without credentials
	link, err := client.PresignGet(ctx, root+"renamed.txt", time.Hour)
	if err != nil {
		t.Fatalf("presign: %v", err)
	}
	resp, err := http.Get(link)
	if err != nil {
		t.Fatalf("fetch presigned: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || string(body) != "yoke manage probe" {
		t.Fatalf("presigned fetch: status %d body %q", resp.StatusCode, body)
	}
	t.Log("OK presigned link fetch")

	// stats for the confirmation dialog: placeholder + 3 files
	stats, err := client.StatPrefix(root)
	if err != nil {
		t.Fatalf("stat prefix: %v", err)
	}
	if stats.Count != 4 {
		t.Fatalf("stat prefix count %d, want 4", stats.Count)
	}
	t.Logf("OK stat prefix: %d objects, %d bytes", stats.Count, stats.Size)

	// recursive delete with progress
	var progressed int64
	if err := client.DeletePrefix(ctx, root, func(n int64) { progressed = n }); err != nil {
		t.Fatalf("delete prefix: %v", err)
	}
	if progressed != stats.Count {
		t.Fatalf("delete progress reached %d, want %d", progressed, stats.Count)
	}
	after, err := client.StatPrefix(root)
	if err != nil {
		t.Fatalf("stat after delete: %v", err)
	}
	if after.Count != 0 {
		t.Fatalf("%d objects remain after recursive delete", after.Count)
	}
	t.Logf("OK recursive delete: %d objects removed, prefix empty", progressed)
}
