package server

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestStaticDocsRoutes(t *testing.T) {
	db, mock, closeDB := mockDatabase(t)
	defer closeDB()

	app := NewApp(db)

	tests := []struct {
		path        string
		contentType string
		contains    string
	}{
		{path: "/", contentType: "text/html", contains: "Building Management"},
		{path: "/swagger", contentType: "text/html", contains: "SwaggerUIBundle"},
		{path: "/openapi.yaml", contentType: "application/yaml", contains: "openapi: 3.0.3"},
	}

	for _, tt := range tests {
		req := httptest.NewRequest(http.MethodGet, tt.path, nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("%s request failed: %v", tt.path, err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s status = %d, want %d", tt.path, resp.StatusCode, http.StatusOK)
		}
		if got := resp.Header.Get("Content-Type"); !strings.Contains(got, tt.contentType) {
			t.Fatalf("%s content-type = %q, want %q", tt.path, got, tt.contentType)
		}

		buf := new(bytes.Buffer)
		if _, err := buf.ReadFrom(resp.Body); err != nil {
			t.Fatalf("%s body read failed: %v", tt.path, err)
		}
		if !strings.Contains(buf.String(), tt.contains) {
			t.Fatalf("%s body does not contain %q", tt.path, tt.contains)
		}
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestHealthRoute(t *testing.T) {
	db, mock, closeDB := mockDatabase(t)
	defer closeDB()
	mock.ExpectPing()

	resp := performRequest(t, NewApp(db), http.MethodGet, "/health", "")
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	assertJSONField(t, resp, "status", "ok")

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestInvalidPathIDsReturnBadRequest(t *testing.T) {
	db, _, closeDB := mockDatabase(t)
	defer closeDB()
	app := NewApp(db)

	paths := []string{
		"/buildings/not-a-number",
		"/apartments/not-a-number",
		"/apartments/building/not-a-number",
	}

	for _, path := range paths {
		resp := performRequest(t, app, http.MethodGet, path, "")
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s status = %d, want %d", path, resp.StatusCode, http.StatusBadRequest)
		}
	}
}

func TestCreateBuildingValidation(t *testing.T) {
	db, _, closeDB := mockDatabase(t)
	defer closeDB()

	resp := performRequest(t, NewApp(db), http.MethodPost, "/buildings", `{"name":" ","address":" "}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
	}
	assertJSONField(t, resp, "error", "name and address are required")
}

func TestCreateApartmentValidation(t *testing.T) {
	db, _, closeDB := mockDatabase(t)
	defer closeDB()

	resp := performRequest(t, NewApp(db), http.MethodPost, "/apartments", `{"building_id":0,"number":"","floor":-1,"sq_meters":0}`)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
	}
	assertJSONField(t, resp, "error", "building_id, number, non-negative floor, and positive sq_meters are required")
}

func TestIntegrationBuildingAndApartmentFlow(t *testing.T) {
	dsn := os.Getenv("INTEGRATION_DATABASE_URL")
	if dsn == "" {
		t.Skip("set INTEGRATION_DATABASE_URL to run Postgres integration tests")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()

	if err := runMigrations(db); err != nil {
		t.Fatalf("migrate db: %v", err)
	}
	cleanupIntegrationData(t, db)
	defer cleanupIntegrationData(t, db)

	app := NewApp(db)

	resp := performRequest(t, app, http.MethodPost, "/buildings", `{"name":"Test Tower","address":"1 Test Lane"}`)
	assertStatus(t, resp, http.StatusCreated)
	assertJSONField(t, resp, "address", "1 Test Lane")

	resp = performRequest(t, app, http.MethodPost, "/buildings", `{"name":"Test Tower","address":"2 Test Lane"}`)
	assertStatus(t, resp, http.StatusOK)
	assertJSONField(t, resp, "address", "2 Test Lane")

	resp = performRequest(t, app, http.MethodPost, "/apartments", `{"building_id":1,"number":"7C","floor":7,"sq_meters":88}`)
	assertStatus(t, resp, http.StatusCreated)
	assertJSONField(t, resp, "number", "7C")

	resp = performRequest(t, app, http.MethodPost, "/apartments", `{"building_id":1,"number":"7C","floor":7,"sq_meters":92}`)
	assertStatus(t, resp, http.StatusOK)
	assertJSONNumber(t, resp, "sq_meters", 92)

	resp = performRequest(t, app, http.MethodGet, "/buildings?include=apartments", "")
	assertStatus(t, resp, http.StatusOK)

	resp = performRequest(t, app, http.MethodGet, "/apartments/building/1", "")
	assertStatus(t, resp, http.StatusOK)
}

func mockDatabase(t *testing.T) (*sql.DB, sqlmock.Sqlmock, func()) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatalf("create sqlmock: %v", err)
	}
	return db, mock, func() {
		mock.ExpectClose()
		if err := db.Close(); err != nil {
			t.Fatalf("close db: %v", err)
		}
	}
}

func performRequest(t *testing.T, app interface {
	Test(*http.Request, ...int) (*http.Response, error)
}, method string, path string, body string) *http.Response {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("%s %s failed: %v", method, path, err)
	}
	return resp
}

func assertStatus(t *testing.T, resp *http.Response, want int) {
	t.Helper()
	if resp.StatusCode != want {
		resp.Body.Close()
		t.Fatalf("status = %d, want %d", resp.StatusCode, want)
	}
}

func assertJSONField(t *testing.T, resp *http.Response, key string, want string) {
	t.Helper()
	var got map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	if got[key] != want {
		t.Fatalf("%s = %#v, want %q", key, got[key], want)
	}
}

func assertJSONNumber(t *testing.T, resp *http.Response, key string, want float64) {
	t.Helper()
	var got map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	if got[key] != want {
		t.Fatalf("%s = %#v, want %v", key, got[key], want)
	}
}

func cleanupIntegrationData(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.Exec(`TRUNCATE apartment, building RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("cleanup integration data: %v", err)
	}
}
