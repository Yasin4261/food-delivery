package service_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"strings"
	"testing"

	"github.com/Yasin4261/food-delivery/internal/domain"
	"github.com/Yasin4261/food-delivery/internal/service"
)

// fakeFileStore records saves in memory.
type fakeFileStore struct {
	saved map[string][]byte
	n     int
}

func newFakeFileStore() *fakeFileStore { return &fakeFileStore{saved: map[string][]byte{}} }

func (f *fakeFileStore) Save(_ context.Context, ext string, content io.Reader) (string, error) {
	f.n++
	data, err := io.ReadAll(content)
	if err != nil {
		return "", err
	}
	url := "/uploads/fake-" + strings.Repeat("0", f.n) + ext
	f.saved[url] = data
	return url, nil
}

// tinyJPEG / tinyPNG return minimal real images.
func tinyJPEG(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2)), nil); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return &buf
}

func tinyPNG(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return &buf
}

// uploadFixture: user 1 is a chef owning dish 10; user 2 is a chef owning
// nothing; user 3 has no chef profile.
func uploadFixture(t *testing.T) (*service.UploadService, *fakeFileStore, *fakeMenuItemRepo, *fakeChefRepo) {
	t.Helper()
	ctx := context.Background()
	chefs := newFakeChefRepo()
	for _, uid := range []int{1, 2} {
		if err := chefs.Create(ctx, &domain.Chef{UserID: uid, IsActive: true}); err != nil {
			t.Fatalf("seed chef: %v", err)
		}
	}
	items := newFakeMenuItemRepo()
	item := domain.NewMenuItem(1, 1, "Soup", 5)
	if err := items.Create(ctx, item); err != nil {
		t.Fatalf("seed item: %v", err)
	}
	store := newFakeFileStore()
	return service.NewUploadService(store, chefs, items), store, items, chefs
}

func TestUploadService_DishImage(t *testing.T) {
	svc, store, items, _ := uploadFixture(t)
	ctx := context.Background()

	url, err := svc.UploadDishImage(ctx, 1, 1, tinyJPEG(t))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if !strings.HasSuffix(url, ".jpg") {
		t.Errorf("url = %q, want .jpg", url)
	}
	// The stored bytes are a decodable image (re-encoded, not passthrough).
	if _, format, err := image.Decode(bytes.NewReader(store.saved[url])); err != nil || format != "jpeg" {
		t.Errorf("stored content not a jpeg: %v/%q", err, format)
	}
	// The dish row points at the new URL.
	item, _ := items.FindByID(ctx, 1)
	if item.ImageURL == nil || *item.ImageURL != url {
		t.Errorf("image_url not persisted: %+v", item.ImageURL)
	}

	// PNG keeps its format.
	pngURL, err := svc.UploadDishImage(ctx, 1, 1, tinyPNG(t))
	if err != nil || !strings.HasSuffix(pngURL, ".png") {
		t.Errorf("png upload = %q (%v), want .png", pngURL, err)
	}
}

func TestUploadService_Authorization(t *testing.T) {
	svc, store, _, _ := uploadFixture(t)
	ctx := context.Background()

	// Another chef's dish -> forbidden, nothing stored.
	if _, err := svc.UploadDishImage(ctx, 2, 1, tinyJPEG(t)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("foreign dish = %v, want ErrForbidden", err)
	}
	// No chef profile -> chef not found.
	if _, err := svc.UploadDishImage(ctx, 3, 1, tinyJPEG(t)); !errors.Is(err, domain.ErrChefNotFound) {
		t.Errorf("no profile = %v, want ErrChefNotFound", err)
	}
	if store.n != 0 {
		t.Errorf("store touched %d times on rejected uploads, want 0", store.n)
	}
}

func TestUploadService_RejectsNonImages(t *testing.T) {
	svc, store, _, _ := uploadFixture(t)
	ctx := context.Background()

	payloads := map[string]io.Reader{
		"html":       strings.NewReader("<script>alert(1)</script>"),
		"empty":      strings.NewReader(""),
		"fake magic": strings.NewReader("\xff\xd8\xff not really a jpeg"),
	}
	for name, r := range payloads {
		if _, err := svc.UploadDishImage(ctx, 1, 1, r); !errors.Is(err, domain.ErrUnsupportedImage) {
			t.Errorf("%s = %v, want ErrUnsupportedImage", name, err)
		}
	}
	if store.n != 0 {
		t.Errorf("store touched for invalid payloads")
	}
}

// Re-encoding strips trailing/embedded metadata: bytes after the JPEG EOI
// (where EXIF-hidden payloads often ride) never reach storage.
func TestUploadService_ReencodeDropsTrailingPayload(t *testing.T) {
	svc, store, _, _ := uploadFixture(t)
	ctx := context.Background()

	img := tinyJPEG(t)
	img.WriteString("SECRET-PAYLOAD-AFTER-EOI")
	url, err := svc.UploadKitchenImage(ctx, 1, img)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if bytes.Contains(store.saved[url], []byte("SECRET-PAYLOAD-AFTER-EOI")) {
		t.Error("trailing payload survived re-encoding")
	}
}

func TestUploadService_KitchenImage(t *testing.T) {
	svc, _, _, chefs := uploadFixture(t)
	ctx := context.Background()

	url, err := svc.UploadKitchenImage(ctx, 1, tinyPNG(t))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	chef, _ := chefs.FindByUserID(ctx, 1)
	if chef.ImageURL == nil || *chef.ImageURL != url {
		t.Errorf("kitchen image_url not persisted: %+v", chef.ImageURL)
	}
}

func TestUploadService_DishGallery(t *testing.T) {
	svc, store, items, _ := uploadFixture(t)
	ctx := context.Background()

	// Append two photos.
	urls, err := svc.AddDishGalleryImage(ctx, 1, 1, tinyJPEG(t))
	if err != nil || len(urls) != 1 {
		t.Fatalf("add 1 = %v (%v), want 1 url", urls, err)
	}
	urls, err = svc.AddDishGalleryImage(ctx, 1, 1, tinyPNG(t))
	if err != nil || len(urls) != 2 {
		t.Fatalf("add 2 = %v (%v), want 2 urls", urls, err)
	}
	// Persisted as a JSON array on the dish.
	item, _ := items.FindByID(ctx, 1)
	if item.Images == nil || !strings.HasPrefix(*item.Images, "[") {
		t.Errorf("images not persisted as JSON array: %v", item.Images)
	}
	if store.n != 2 {
		t.Errorf("store saves = %d, want 2", store.n)
	}

	// Remove the first.
	remaining, err := svc.RemoveDishGalleryImage(ctx, 1, 1, urls[0])
	if err != nil || len(remaining) != 1 || remaining[0] != urls[1] {
		t.Fatalf("remove = %v (%v), want just the second url", remaining, err)
	}

	// Removing the last clears the column (nil, not "[]").
	empty, err := svc.RemoveDishGalleryImage(ctx, 1, 1, remaining[0])
	if err != nil || len(empty) != 0 {
		t.Fatalf("remove last = %v (%v), want empty", empty, err)
	}
	item, _ = items.FindByID(ctx, 1)
	if item.Images != nil {
		t.Errorf("empty gallery should clear the column, got %v", *item.Images)
	}
}

func TestUploadService_DishGalleryCapAndAuth(t *testing.T) {
	svc, store, _, _ := uploadFixture(t)
	ctx := context.Background()

	// Fill to the cap.
	for i := 0; i < service.MaxGalleryImages; i++ {
		if _, err := svc.AddDishGalleryImage(ctx, 1, 1, tinyJPEG(t)); err != nil {
			t.Fatalf("add %d: %v", i, err)
		}
	}
	// One more is rejected; nothing stored.
	before := store.n
	if _, err := svc.AddDishGalleryImage(ctx, 1, 1, tinyJPEG(t)); !errors.Is(err, domain.ErrGalleryFull) {
		t.Errorf("over cap = %v, want ErrGalleryFull", err)
	}
	if store.n != before {
		t.Error("rejected gallery upload still hit the store")
	}

	// Another chef can't touch dish 1's gallery.
	if _, err := svc.AddDishGalleryImage(ctx, 2, 1, tinyJPEG(t)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("foreign gallery add = %v, want ErrForbidden", err)
	}
	if _, err := svc.RemoveDishGalleryImage(ctx, 2, 1, "x"); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("foreign gallery remove = %v, want ErrForbidden", err)
	}
}

func TestUploadService_RejectsOverLimitDimensions(t *testing.T) {
	svc, store, _, _ := uploadFixture(t)
	data := tinyPNG(t).Bytes()
	// Change just the PNG header. DecodeConfig can read it without decoding pixels.
	binary.BigEndian.PutUint32(data[16:20], 9000)
	binary.BigEndian.PutUint32(data[29:33], crc32.ChecksumIEEE(data[12:29]))
	if cfg, err := png.DecodeConfig(bytes.NewReader(data)); err != nil || cfg.Width != 9000 {
		t.Fatalf("invalid test header: %v", err)
	}
	if _, err := svc.UploadDishImage(context.Background(), 1, 1, bytes.NewReader(data)); !errors.Is(err, domain.ErrUnsupportedImage) {
		t.Fatalf("large dimensions: %v", err)
	}
	if store.n != 0 {
		t.Fatal("oversized image reached storage")
	}
}
