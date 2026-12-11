package storage

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/gogafuga/marketplace/backend/internal/config"
)

func TestPresignedURLUsesPublicEndpointWithoutNetworkLookup(t *testing.T) {
	store, err := NewMinIO(config.MinIOConfig{
		Endpoint:         "internal-unreachable.invalid:9000",
		PublicEndpoint:   "localhost:9000",
		Region:           "us-east-1",
		AccessKey:        "test-access",
		SecretKey:        "test-secret",
		Bucket:           "product-images",
		OperationTimeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	signed, err := store.PresignedURL(context.Background(), "products/42/image", 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(signed)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Host != "localhost:9000" || parsed.Path != "/product-images/products/42/image" {
		t.Fatalf("unexpected public URL: host=%s path=%s", parsed.Host, parsed.Path)
	}
	if parsed.Query().Get("X-Amz-Expires") != "900" || parsed.Query().Get("X-Amz-Signature") == "" {
		t.Fatal("expected signed URL with 15 minute expiry")
	}
	if store.client.EndpointURL().Host != "internal-unreachable.invalid:9000" {
		t.Fatal("internal operations must keep their Docker endpoint")
	}
}
