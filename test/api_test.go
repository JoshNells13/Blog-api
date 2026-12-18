package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"blog-api/config"
	"blog-api/models"
	"blog-api/routes"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

func setupTestEnv(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	_ = os.Setenv("JWT_SECRET", "test_secret_key_for_blog_management_api")
	_ = os.Setenv("JWT_EXPIRES_HOURS", "24")
	_ = os.Setenv("ADMIN_NAME", "Test Admin")
	_ = os.Setenv("ADMIN_EMAIL", "admin@test.local")
	_ = os.Setenv("ADMIN_PASSWORD", "adminpass123")

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open in-memory sqlite: %v", err)
	}

	// Enable foreign keys in SQLite
	db.Exec("PRAGMA foreign_keys = ON")

	if err := config.MigrateDatabase(db); err != nil {
		t.Fatalf("failed to migrate test database: %v", err)
	}
	if err := config.SeedAdminUser(db); err != nil {
		t.Fatalf("failed to seed admin user: %v", err)
	}

	config.DB = db
	return routes.SetupRouter()
}

func performJSONRequest(r *gin.Engine, method, path string, payload interface{}, token string) *httptest.ResponseRecorder {
	var bodyReader *bytes.Reader
	if payload != nil {
		raw, _ := json.Marshal(payload)
		bodyReader = bytes.NewReader(raw)
	} else {
		bodyReader = bytes.NewReader(nil)
	}

	req, _ := http.NewRequest(method, path, bodyReader)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func decodeBody(t *testing.T, w *httptest.ResponseRecorder) map[string]interface{} {
	t.Helper()
	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode JSON (%s): %v", w.Body.String(), err)
	}
	return resp
}

func loginAndGetToken(t *testing.T, r *gin.Engine, email, password string) string {
	t.Helper()
	w := performJSONRequest(r, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    email,
		"password": password,
	}, "")
	if w.Code != http.StatusOK {
		t.Fatalf("expected login 200 for %s, got %d: %s", email, w.Code, w.Body.String())
	}
	resp := decodeBody(t, w)
	data := resp["data"].(map[string]interface{})
	return data["token"].(string)
}

func TestBlogManagementAPIFullFlow(t *testing.T) {
	router := setupTestEnv(t)

	// 1. Register User A & User B, verify bcrypt & duplicate email rejection
	w := performJSONRequest(router, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"name":     "Alice Writer",
		"email":    "alice@example.com",
		"password": "password123",
	}, "")
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 on register, got %d: %s", w.Code, w.Body.String())
	}
	regResp := decodeBody(t, w)
	regUser := regResp["data"].(map[string]interface{})
	if _, hasPassword := regUser["password"]; hasPassword {
		t.Fatalf("password field must not be exposed in API response")
	}
	if regUser["role"] != models.RoleUser {
		t.Fatalf("expected role 'user', got %v", regUser["role"])
	}

	var dbAlice models.User
	if err := config.DB.Where("email = ?", "alice@example.com").First(&dbAlice).Error; err != nil {
		t.Fatalf("alice not found in DB: %v", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(dbAlice.Password), []byte("password123")); err != nil {
		t.Fatalf("stored password is not a valid bcrypt hash: %v", err)
	}

	// Duplicate email must fail with 409 Conflict
	wDup := performJSONRequest(router, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"name":     "Alice Clone",
		"email":    "ALICE@example.com",
		"password": "password123",
	}, "")
	if wDup.Code != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate email, got %d", wDup.Code)
	}

	// Register User B
	wBob := performJSONRequest(router, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"name":     "Bob Reader",
		"email":    "bob@example.com",
		"password": "password123",
	}, "")
	if wBob.Code != http.StatusCreated {
		t.Fatalf("expected 201 registering Bob, got %d", wBob.Code)
	}

	// Invalid login
	wBadLogin := performJSONRequest(router, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    "alice@example.com",
		"password": "wrongpassword",
	}, "")
	if wBadLogin.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on invalid password, got %d", wBadLogin.Code)
	}

	// Valid logins
	aliceToken := loginAndGetToken(t, router, "alice@example.com", "password123")
	bobToken := loginAndGetToken(t, router, "bob@example.com", "password123")
	adminToken := loginAndGetToken(t, router, "admin@test.local", "adminpass123")

	// Profile endpoint (/api/v1/auth/me)
	wMeUnauth := performJSONRequest(router, http.MethodGet, "/api/v1/auth/me", nil, "")
	if wMeUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token on /auth/me, got %d", wMeUnauth.Code)
	}
	wMe := performJSONRequest(router, http.MethodGet, "/api/v1/auth/me", nil, aliceToken)
	if wMe.Code != http.StatusOK {
		t.Fatalf("expected 200 on /auth/me, got %d", wMe.Code)
	}

	// 2. Category Management (Admin Only for write, Public for read)
	wCatForbidden := performJSONRequest(router, http.MethodPost, "/api/v1/categories", map[string]string{
		"name": "Golang",
	}, aliceToken)
	if wCatForbidden.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when non-admin creates category, got %d", wCatForbidden.Code)
	}

	wCat1 := performJSONRequest(router, http.MethodPost, "/api/v1/categories", map[string]string{
		"name":        "Golang",
		"description": "Articles about Go programming",
	}, adminToken)
	if wCat1.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating category 1, got %d: %s", wCat1.Code, wCat1.Body.String())
	}
	cat1ID := uint(decodeBody(t, wCat1)["data"].(map[string]interface{})["id"].(float64))

	wCat2 := performJSONRequest(router, http.MethodPost, "/api/v1/categories", map[string]string{
		"name":        "Architecture",
		"description": "System design & architecture",
	}, adminToken)
	if wCat2.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating category 2, got %d", wCat2.Code)
	}
	cat2ID := uint(decodeBody(t, wCat2)["data"].(map[string]interface{})["id"].(float64))

	// Public list & detail categories
	wListCat := performJSONRequest(router, http.MethodGet, "/api/v1/categories", nil, "")
	if wListCat.Code != http.StatusOK {
		t.Fatalf("expected 200 listing categories, got %d", wListCat.Code)
	}
	wUpdateCat := performJSONRequest(router, http.MethodPut, fmt.Sprintf("/api/v1/categories/%d", cat2ID), map[string]string{
		"name":        "Backend Architecture",
		"description": "Updated description",
	}, adminToken)
	if wUpdateCat.Code != http.StatusOK {
		t.Fatalf("expected 200 updating category, got %d", wUpdateCat.Code)
	}

	// 3. Post Management (Ownership, Slugs, Draft vs Published)
	wPost1 := performJSONRequest(router, http.MethodPost, "/api/v1/posts", map[string]interface{}{
		"title":       "Belajar Golang Gin dan GORM",
		"content":     "Panduan lengkap membangun REST API dengan Gin dan GORM.",
		"category_id": cat1ID,
		"status":      "published",
	}, aliceToken)
	if wPost1.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating post 1, got %d: %s", wPost1.Code, wPost1.Body.String())
	}
	post1Data := decodeBody(t, wPost1)["data"].(map[string]interface{})
	post1ID := uint(post1Data["id"].(float64))
	post1Slug := post1Data["slug"].(string)
	if post1Slug != "belajar-golang-gin-dan-gorm" {
		t.Fatalf("unexpected slug: %s", post1Slug)
	}

	// Explicit duplicate slug must be rejected (Business Rule 8)
	wDupSlug := performJSONRequest(router, http.MethodPost, "/api/v1/posts", map[string]interface{}{
		"title":   "Judul Lain",
		"slug":    post1Slug,
		"content": "Konten lain",
		"status":  "published",
	}, aliceToken)
	if wDupSlug.Code != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate explicit slug, got %d", wDupSlug.Code)
	}

	// Create a Draft post owned by Alice
	wDraftAlice := performJSONRequest(router, http.MethodPost, "/api/v1/posts", map[string]interface{}{
		"title":       "Catatan Draft Rahasia Alice",
		"content":     "Masih dalam penulisan.",
		"category_id": cat1ID,
		"status":      "draft",
	}, aliceToken)
	if wDraftAlice.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating draft post, got %d", wDraftAlice.Code)
	}
	draftAliceID := uint(decodeBody(t, wDraftAlice)["data"].(map[string]interface{})["id"].(float64))

	// Create a Draft post owned by Bob
	wDraftBob := performJSONRequest(router, http.MethodPost, "/api/v1/posts", map[string]interface{}{
		"title":   "Draft Milik Bob",
		"content": "Draft pribadi Bob.",
		"status":  "draft",
	}, bobToken)
	if wDraftBob.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating Bob draft post, got %d", wDraftBob.Code)
	}

	// Guest can read Published post by ID and by Slug (FR-008, Business Rule 6)
	wGetByID := performJSONRequest(router, http.MethodGet, fmt.Sprintf("/api/v1/posts/%d", post1ID), nil, "")
	if wGetByID.Code != http.StatusOK {
		t.Fatalf("expected 200 reading published post by ID, got %d", wGetByID.Code)
	}
	wGetBySlug := performJSONRequest(router, http.MethodGet, "/api/v1/posts/"+post1Slug, nil, "")
	if wGetBySlug.Code != http.StatusOK {
		t.Fatalf("expected 200 reading published post by slug, got %d", wGetBySlug.Code)
	}

	// Guest CANNOT read Draft post (Business Rule 5)
	wGuestDraft := performJSONRequest(router, http.MethodGet, fmt.Sprintf("/api/v1/posts/%d", draftAliceID), nil, "")
	if wGuestDraft.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when guest reads draft post, got %d", wGuestDraft.Code)
	}

	// Bob CANNOT read Alice's Draft post
	wBobReadAliceDraft := performJSONRequest(router, http.MethodGet, fmt.Sprintf("/api/v1/posts/%d", draftAliceID), nil, bobToken)
	if wBobReadAliceDraft.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when Bob reads Alice's draft, got %d", wBobReadAliceDraft.Code)
	}

	// Alice CAN read her own Draft post, and Admin CAN read Alice's Draft post
	wAliceReadDraft := performJSONRequest(router, http.MethodGet, fmt.Sprintf("/api/v1/posts/%d", draftAliceID), nil, aliceToken)
	if wAliceReadDraft.Code != http.StatusOK {
		t.Fatalf("expected 200 when Alice reads her own draft, got %d", wAliceReadDraft.Code)
	}
	wAdminReadDraft := performJSONRequest(router, http.MethodGet, fmt.Sprintf("/api/v1/posts/%d", draftAliceID), nil, adminToken)
	if wAdminReadDraft.Code != http.StatusOK {
		t.Fatalf("expected 200 when Admin reads Alice's draft, got %d", wAdminReadDraft.Code)
	}

	// Bob CANNOT update or delete Alice's post (FR-012, Business Rule 4)
	wBobUpdateAlice := performJSONRequest(router, http.MethodPut, fmt.Sprintf("/api/v1/posts/%d", post1ID), map[string]interface{}{
		"title": "Dibajak oleh Bob",
	}, bobToken)
	if wBobUpdateAlice.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when Bob updates Alice's post, got %d", wBobUpdateAlice.Code)
	}
	wBobDeleteAlice := performJSONRequest(router, http.MethodDelete, fmt.Sprintf("/api/v1/posts/%d", post1ID), nil, bobToken)
	if wBobDeleteAlice.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when Bob deletes Alice's post, got %d", wBobDeleteAlice.Code)
	}

	// Alice CAN update her post
	wAliceUpdate := performJSONRequest(router, http.MethodPut, fmt.Sprintf("/api/v1/posts/%d", post1ID), map[string]interface{}{
		"title":   "Belajar Golang Gin dan GORM Edisi Revisi",
		"content": "Konten yang telah diperbarui oleh pemilik.",
	}, aliceToken)
	if wAliceUpdate.Code != http.StatusOK {
		t.Fatalf("expected 200 when Alice updates her post, got %d: %s", wAliceUpdate.Code, wAliceUpdate.Body.String())
	}

	// 4. Category deletion rule (Business Rule 10)
	// Category 1 is used by posts -> must reject with 409 Conflict
	wDelUsedCat := performJSONRequest(router, http.MethodDelete, fmt.Sprintf("/api/v1/categories/%d", cat1ID), nil, adminToken)
	if wDelUsedCat.Code != http.StatusConflict {
		t.Fatalf("expected 409 deleting category in use, got %d", wDelUsedCat.Code)
	}
	// Category 2 is unused -> must succeed with 200 OK
	wDelUnusedCat := performJSONRequest(router, http.MethodDelete, fmt.Sprintf("/api/v1/categories/%d", cat2ID), nil, adminToken)
	if wDelUnusedCat.Code != http.StatusOK {
		t.Fatalf("expected 200 deleting unused category, got %d", wDelUnusedCat.Code)
	}

	// 5. Search, Filtering, and Pagination
	// Add 2 more published posts for pagination testing
	for i := 1; i <= 2; i++ {
		wExtra := performJSONRequest(router, http.MethodPost, "/api/v1/posts", map[string]interface{}{
			"title":       fmt.Sprintf("Tips PostgreSQL Bagian %d", i),
			"content":     "Optimasi query database.",
			"category_id": cat1ID,
			"status":      "published",
		}, bobToken)
		if wExtra.Code != http.StatusCreated {
			t.Fatalf("expected 201 creating extra post %d, got %d", i, wExtra.Code)
		}
	}

	// Guest list: should see only the 3 published posts (no drafts)
	wGuestList := performJSONRequest(router, http.MethodGet, "/api/v1/posts?page=1&limit=2", nil, "")
	if wGuestList.Code != http.StatusOK {
		t.Fatalf("expected 200 listing posts for guest, got %d", wGuestList.Code)
	}
	guestListBody := decodeBody(t, wGuestList)
	guestPosts := guestListBody["data"].([]interface{})
	guestMeta := guestListBody["meta"].(map[string]interface{})
	if len(guestPosts) != 2 || int(guestMeta["total_items"].(float64)) != 3 || int(guestMeta["total_pages"].(float64)) != 2 {
		t.Fatalf("unexpected pagination result: items=%d meta=%v", len(guestPosts), guestMeta)
	}

	// Guest filter ?status=draft -> 403 Forbidden
	wGuestDraftFilter := performJSONRequest(router, http.MethodGet, "/api/v1/posts?status=draft", nil, "")
	if wGuestDraftFilter.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when guest filters status=draft, got %d", wGuestDraftFilter.Code)
	}

	// Alice filter ?status=draft -> sees only her 1 draft (not Bob's draft!)
	wAliceDraftFilter := performJSONRequest(router, http.MethodGet, "/api/v1/posts?status=draft", nil, aliceToken)
	if wAliceDraftFilter.Code != http.StatusOK {
		t.Fatalf("expected 200 when Alice filters status=draft, got %d", wAliceDraftFilter.Code)
	}
	aliceDrafts := decodeBody(t, wAliceDraftFilter)["data"].([]interface{})
	if len(aliceDrafts) != 1 {
		t.Fatalf("expected Alice to see only her 1 draft, got %d", len(aliceDrafts))
	}

	// Admin filter ?status=draft -> sees both Alice's and Bob's drafts (2 total)
	wAdminDraftFilter := performJSONRequest(router, http.MethodGet, "/api/v1/posts?status=draft", nil, adminToken)
	if wAdminDraftFilter.Code != http.StatusOK {
		t.Fatalf("expected 200 when Admin filters status=draft, got %d", wAdminDraftFilter.Code)
	}
	adminDrafts := decodeBody(t, wAdminDraftFilter)["data"].([]interface{})
	if len(adminDrafts) != 2 {
		t.Fatalf("expected Admin to see 2 drafts, got %d", len(adminDrafts))
	}

	// Search filter (?search=golang)
	wSearch := performJSONRequest(router, http.MethodGet, "/api/v1/posts?search=golang", nil, "")
	if wSearch.Code != http.StatusOK {
		t.Fatalf("expected 200 on search, got %d", wSearch.Code)
	}
	searchPosts := decodeBody(t, wSearch)["data"].([]interface{})
	if len(searchPosts) != 1 {
		t.Fatalf("expected 1 post matching 'golang', got %d", len(searchPosts))
	}

	// 6. Delete Post (Business Rule 9)
	wDelPost := performJSONRequest(router, http.MethodDelete, fmt.Sprintf("/api/v1/posts/%d", post1ID), nil, aliceToken)
	if wDelPost.Code != http.StatusOK {
		t.Fatalf("expected 200 deleting post, got %d", wDelPost.Code)
	}
	wGetDeleted := performJSONRequest(router, http.MethodGet, fmt.Sprintf("/api/v1/posts/%d", post1ID), nil, "")
	if wGetDeleted.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after post deleted, got %d", wGetDeleted.Code)
	}
}
