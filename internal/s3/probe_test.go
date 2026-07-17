package s3

import (
	"os"
	"testing"
)

// Temporary live-connection probe, run manually with YOKE_TEST_* env
// vars set. Not part of the repo's test suite.
func TestProbe(t *testing.T) {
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
		t.Fatalf("connect %s: %v", endpoint, err)
	}
	t.Logf("OK connect %s", endpoint)

	page, err := client.List("", "", 100)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	t.Logf("OK list: %d entries (hasMore=%v)", len(page.Entries), page.HasMore)
	for _, e := range page.Entries {
		t.Logf("  folder=%v %-40s %d", e.IsFolder, e.Name, e.Size)
	}
}
