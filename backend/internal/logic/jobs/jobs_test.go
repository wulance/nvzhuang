package jobs

import (
	"context"
	"testing"
)

func TestReadLocalAssetBlocksPathTraversal(t *testing.T) {
	traversalInputs := []string{
		"../../../README.md",
		"../backend/manifest/config/config.example.yaml",
		"/etc/passwd",
		"assets/../../README.md",
		"http://example.com/nvzhuang/assets/../../README.md",
	}
	for _, input := range traversalInputs {
		if _, ok := readLocalAssetIfExists(input); ok {
			t.Fatalf("expected path traversal input %q to be rejected", input)
		}
	}
}

func TestFetchOrDecodeBase64BlocksLoopbackSSRF(t *testing.T) {
	_, err := fetchOrDecodeBase64(context.Background(), "http://127.0.0.1:8000/readyz")
	if err == nil {
		t.Fatal("expected loopback URL fetch to be blocked by SSRF protection")
	}
}
