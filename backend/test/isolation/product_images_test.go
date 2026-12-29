//go:build integration

package isolation

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/color"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tejas1112001/POS_inventory/backend/internal/files"
	"github.com/tejas1112001/POS_inventory/backend/internal/plans"
)

func uploadRaw(t *testing.T, l, tok, purpose string, raw []byte) resp {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("purpose", purpose)
	fw, _ := mw.CreateFormFile("file", "x")
	_, _ = fw.Write(raw)
	_ = mw.Close()
	req, _ := http.NewRequest("POST", baseURL+"/api/files", &body)
	req.Host = tenants[l].Host
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("X-Forwarded-For", "10.200.0.1")
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	out := resp{Code: res.StatusCode, Raw: string(b)}
	_ = json.Unmarshal(b, &out.Body)
	return out
}

func picture(t *testing.T, n int) []byte {
	t.Helper()
	uri := pngDataURI(t, color.RGBA{R: uint8(n * 40), G: 90, A: 255})
	raw, err := base64.StdEncoding.DecodeString(uri[strings.Index(uri, ",")+1:])
	require.NoError(t, err)
	return raw
}

// uploadPicture uploads one product picture and returns its file ID.
func uploadPicture(t *testing.T, l, tok string, n int) string {
	t.Helper()
	up := uploadRaw(t, l, tok, "product_image", picture(t, n))
	require.Equal(t, 201, up.Code, up.Raw)
	return up.Body["id"].(string)
}

// pictureIDs are the file IDs of a record's images, whatever the URL form.
func pictureIDs(t *testing.T, body map[string]any) []string {
	t.Helper()
	out := []string{}
	for _, u := range body["images"].([]any) {
		s := u.(string)
		out = append(out, s[strings.LastIndex(s, "/")+1:])
	}
	return out
}

func urlsOf(ids ...string) []string {
	out := []string{}
	for _, id := range ids {
		out = append(out, "/files/t/"+id)
	}
	return out
}

func storageOf(t *testing.T, l string) (n int64) {
	t.Helper()
	require.NoError(t, admin(t).QueryRow(context.Background(), `SELECT storage_bytes FROM platform.tenants WHERE id = $1`, tenants[l].ID).Scan(&n))
	return n
}

func sizeOf(t *testing.T, l string, ids ...string) (n int64) {
	t.Helper()
	require.NoError(t, admin(t).QueryRow(context.Background(), `SELECT coalesce(sum(size_bytes), 0)::bigint FROM `+schema(l)+`.files WHERE id = ANY($1::uuid[])`, ids).Scan(&n))
	return n
}

func TestProductImages(t *testing.T) {
	tok, _ := ownerLogin(t, "a")
	host := tenants["a"].Host
	store := storeIDs(t, "a", tok)[0]
	ids := []string{}
	for i := range 6 {
		ids = append(ids, uploadPicture(t, "a", tok, i))
	}

	form := func(sku string, more map[string]any) map[string]any {
		b := addFormSingle(sku, store, 7)
		delete(b, "image")
		for k, v := range more {
			b[k] = v
		}
		return b
	}
	// Refused: more than five, twice the same, an empty one, a stranger.
	six := createProduct(t, "a", tok, form("IMG-X", map[string]any{"images": urlsOf(ids...)}))
	require.Equal(t, 400, six.Code, six.Raw)
	require.Contains(t, six.Body["fields"].(map[string]any)["images"], "at most 5")
	for _, bad := range [][]string{{urlsOf(ids[0])[0], "/api/files/" + ids[0]}, {""}, urlsOf("0f8fad5b-d9cb-469f-a165-70867728950e"), {"https://evil.example/x.png"}} {
		r := createProduct(t, "a", tok, form("IMG-X", map[string]any{"images": bad}))
		require.Equal(t, 400, r.Code, r.Raw)
		require.Contains(t, r.Body["fields"], "images", "%v", bad)
	}

	p := createProduct(t, "a", tok, form("IMG-1", map[string]any{"images": urlsOf(ids[:5]...)}))
	require.Equal(t, 201, p.Code, p.Raw)
	pid := p.Body["id"].(float64)
	require.Equal(t, ids[:5], pictureIDs(t, p.Body))
	require.Equal(t, "/api/files/"+ids[0], p.Body["image"], "image is the main picture; private while unpublished")

	// A picture belongs to one product.
	taken := createProduct(t, "a", tok, form("IMG-X", map[string]any{"images": urlsOf(ids[2])}))
	require.Equal(t, 400, taken.Code, taken.Raw)

	variantID := p.Body["ProductVariants"].([]any)[0].(map[string]any)["id"]
	put := func(more map[string]any) resp {
		b := map[string]any{"name": "Pictures", "productType": "single", "variants": []map[string]any{{"id": variantID, "sku": "IMG-1", "price": 10, "cost": 5}}}
		for k, v := range more {
			b[k] = v
		}
		return do(t, rq{method: "PUT", host: host, path: fmt.Sprintf("/api/products/%v", pid), token: tok, body: b})
	}
	// Left out: nothing changes.
	r := put(nil)
	require.Equal(t, 200, r.Code, r.Raw)
	require.Equal(t, ids[:5], pictureIDs(t, r.Body))
	// Another main picture, another order; either URL form is fine.
	r = put(map[string]any{"images": []string{"/api/files/" + ids[3], "/files/t/" + ids[0], "/files/t/" + ids[1], "/files/t/" + ids[2], "/files/t/" + ids[4]}})
	require.Equal(t, 200, r.Code, r.Raw)
	require.Equal(t, []string{ids[3], ids[0], ids[1], ids[2], ids[4]}, pictureIDs(t, r.Body))
	require.Equal(t, "/api/files/"+ids[3], r.Body["image"])

	// Two removed, one added: the storage in use follows.
	before := storageOf(t, "a")
	r = put(map[string]any{"images": urlsOf(ids[3], ids[5], ids[1])})
	require.Equal(t, 200, r.Code, r.Raw)
	require.Equal(t, []string{ids[3], ids[5], ids[1]}, pictureIDs(t, r.Body))
	require.Equal(t, before-sizeOf(t, "a", ids[0], ids[2], ids[4]), storageOf(t, "a"))
	require.Equal(t, 400, put(map[string]any{"images": urlsOf(ids[3], ids[0])}).Code, "a removed picture is gone")

	// The checkout gets the list, a product with one picture does not.
	one := createProduct(t, "a", tok, form("IMG-ONE", map[string]any{"image": pngDataURI(t, color.RGBA{B: 7, A: 255})}))
	require.Equal(t, 201, one.Code, one.Raw)
	require.Len(t, one.Body["images"], 1)
	pos := get(t, host, fmt.Sprintf("/api/products/pos?storeId=%v", store), tok)
	require.Equal(t, 200, pos.Code, pos.Raw)
	seen := 0
	for _, m := range list(t, pos) {
		switch m["id"] {
		case pid:
			seen++
			require.Equal(t, []string{ids[3], ids[5], ids[1]}, pictureIDs(t, m))
		case one.Body["id"]:
			seen++
			require.NotContains(t, m, "images")
			require.NotEmpty(t, m["image"])
		}
	}
	require.Equal(t, 2, seen)

	// Every picture is private until the product is published, then WebP
	// with a small copy, and cached for long.
	for _, id := range []string{ids[3], ids[1]} {
		require.Equal(t, 404, get(t, host, "/files/t/"+id, "").Code)
	}
	publish(t, "a", tok, store, pid, "isPublished")
	for _, id := range []string{ids[3], ids[5], ids[1]} {
		pub := get(t, host, "/files/t/"+id, "")
		require.Equal(t, 200, pub.Code)
		require.Equal(t, "image/webp", pub.Header.Get("Content-Type"))
		require.Equal(t, "public, max-age=604800, s-maxage=3600", pub.Header.Get("Cache-Control"))
	}
	require.Equal(t, 404, get(t, host, "/files/t/"+ids[0], "").Code, "removed")
	require.Equal(t, 404, get(t, tenants["c"].Host, "/files/t/"+ids[1], "").Code, "another shop")

	// Older clients send only image: a new main picture keeps the others,
	// removing it moves the next one up.
	r = put(map[string]any{"image": pngDataURI(t, color.RGBA{G: 200, A: 255})})
	require.Equal(t, 200, r.Code, r.Raw)
	require.Len(t, r.Body["images"], 3)
	require.Equal(t, []string{ids[5], ids[1]}, pictureIDs(t, r.Body)[1:])
	r = put(map[string]any{"image": ""})
	require.Equal(t, 200, r.Code, r.Raw)
	require.Equal(t, []string{ids[5], ids[1]}, pictureIDs(t, r.Body))
	r = put(map[string]any{"images": []string{}})
	require.Equal(t, 200, r.Code, r.Raw)
	require.Empty(t, r.Body["images"])
	require.Nil(t, r.Body["image"])
}

func TestProductImageUploadRules(t *testing.T) {
	tok, _ := ownerLogin(t, "a")
	// 3 MB for product pictures, 2 MB for the others.
	between := append(picture(t, 1), bytes.Repeat([]byte{0}, 5<<19)...) // 2.5 MB: a PNG with padding
	ok := uploadRaw(t, "a", tok, "product_image", between)
	require.Equal(t, 201, ok.Code, ok.Raw)
	require.Less(t, sizeOf(t, "a", ok.Body["id"].(string)), int64(10_000), "stored compressed")
	require.Equal(t, 400, uploadRaw(t, "a", tok, "brand_image", between).Code)
	big := uploadRaw(t, "a", tok, "product_image", append(between, bytes.Repeat([]byte{0}, 1<<20)...))
	require.Equal(t, 400, big.Code, big.Raw)
	require.Contains(t, big.Raw, "at most 3 MB")
	require.Equal(t, 400, uploadRaw(t, "a", tok, "product_image", []byte("<svg onload=alert(1)>")).Code)

	createUser(t, "a", tok, "nopics@iso-a.test", "biller", "nopics-pass-word-1")
	btok, _ := login(t, "a", "nopics@iso-a.test", "nopics-pass-word-1")
	require.Equal(t, 403, uploadRaw(t, "a", btok, "product_image", picture(t, 1)).Code)
}

// TestProductImagesStorageLimit: a full shop cannot upload; uploads never
// saved with a product are swept and give their storage back.
func TestProductImagesStorageLimit(t *testing.T) {
	ctx := context.Background()
	l := billingTenant(t, "bill-pictures")
	tok, _ := ownerLogin(t, l)
	store := storeIDs(t, l, tok)[0]
	used, lost := uploadPicture(t, l, tok, 1), uploadPicture(t, l, tok, 2)
	extra := uploadPicture(t, l, tok, 3)
	b := addFormSingle("IMG-SWEEP", store, 1)
	delete(b, "image")
	b["images"] = urlsOf(used, extra)
	require.Equal(t, 201, createProduct(t, l, tok, b).Code)
	fresh := uploadPicture(t, l, tok, 4)

	before := storageOf(t, l)
	_, err := admin(t).Exec(ctx, `UPDATE platform.tenants SET storage_bytes = 1000::bigint * 1024 * 1024 * 1024 WHERE id = $1`, tenants[l].ID)
	require.NoError(t, err)
	onPlan(t, l, limitPlan(t, "limits_pictures", `{"max_stores":5,"max_users":10,"max_products":100,"max_emails_per_day":300,"max_storage_mb":100}`))
	full := uploadRaw(t, l, tok, "product_image", picture(t, 5))
	require.Contains(t, []int{402, 403, 409, 422}, full.Code, full.Raw)
	require.Contains(t, full.Raw, "storage")
	_, err = admin(t).Exec(ctx, `UPDATE platform.tenants SET storage_bytes = $2 WHERE id = $1`, tenants[l].ID, before)
	require.NoError(t, err)

	_, err = admin(t).Exec(ctx, `UPDATE `+schema(l)+`.files SET created_at = now() - interval '2 days' WHERE id = ANY($1::uuid[])`, []string{used, extra, lost})
	require.NoError(t, err)
	lostSize := sizeOf(t, l, lost)
	st, err := files.NewFSStorage(storageDir)
	require.NoError(t, err)
	log := slog.New(slog.DiscardHandler)
	m := theApp.Worker().Maintenance()
	n, err := m.SweepUploads(ctx, files.NewService(st, m.Jobs, plans.NewService(m.Jobs), log))
	require.NoError(t, err)
	require.GreaterOrEqual(t, n, int64(1))
	var left []string
	rows, err := admin(t).Query(ctx, `SELECT id::text FROM `+schema(l)+`.files WHERE id = ANY($1::uuid[]) AND deleted_at IS NULL`, []string{used, extra, lost, fresh})
	require.NoError(t, err)
	for rows.Next() {
		var s string
		require.NoError(t, rows.Scan(&s))
		left = append(left, s)
	}
	rows.Close()
	require.ElementsMatch(t, []string{used, extra, fresh}, left)
	require.Equal(t, before-lostSize, storageOf(t, l))
}
