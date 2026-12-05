package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"rickrollweb/models"
)

const createAPIURL = "https://nuk.red/private-api/create"

type application struct {
	privateAPIKey string
	httpClient    *http.Client
}

func main() {
	if err := loadDotEnv(".env"); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf(".env の読み込みに失敗しました: %v", err)
	}

	privateAPIKey := os.Getenv("PRIVATE_API_KEY")
	if privateAPIKey == "" {
		log.Fatal("PRIVATE_API_KEYが指定されていません。")
	}

	app := &application{
		privateAPIKey: privateAPIKey,
		httpClient: &http.Client{
			Timeout: 5 * time.Second,
		},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /", app.home)
	mux.HandleFunc("POST /api/create", app.create)

	server := &http.Server{
		Addr:              envOr("ADDR", ":3000"),
		Handler:           securityHeaders(mux),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("リックロールのサービスを起動します: %s", server.Addr)
	log.Fatal(server.ListenAndServe())
}

func (app *application) home(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "public/index.html")
}

func (app *application) create(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	defer r.Body.Close()

	payload, err := json.Marshal(models.CreateShortLink{
		Url: "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
	})
	if err != nil {
		log.Printf("JSONのエンコードに失敗しました: %v", err)
		writeError(w, http.StatusInternalServerError, "エラーが発生しました。")
		return
	}

	req, err := http.NewRequestWithContext(
		r.Context(),
		http.MethodPost,
		createAPIURL,
		bytes.NewReader(payload),
	)
	if err != nil {
		log.Printf("APIリクエストの作成に失敗しました: %v", err)
		writeError(w, http.StatusInternalServerError, "エラーが発生しました。")
		return
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("PRIVATE_API_KEY", app.privateAPIKey)

	resp, err := app.httpClient.Do(req)
	if err != nil {
		log.Printf("短縮URL APIへの接続に失敗しました: %v", err)
		writeError(w, http.StatusBadGateway, "エラーが発生しました。")
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		log.Printf("短縮URL APIがエラーを返しました: status=%d", resp.StatusCode)
		writeError(w, http.StatusBadGateway, "エラーが発生しました。")
		return
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		log.Printf("APIレスポンスの読み込みに失敗しました: %v", err)
		writeError(w, http.StatusBadGateway, "エラーが発生しました。")
		return
	}

	var result models.CreateResponse
	if err := json.Unmarshal(body, &result); err != nil {
		log.Printf("APIレスポンスのJSON解析に失敗しました: %v", err)
		writeError(w, http.StatusBadGateway, "エラーが発生しました。")
		return
	}

	if result.Code == "" {
		writeError(w, http.StatusBadGateway, "エラーが発生しました。")
		return
	}

	writeJSON(w, http.StatusCreated, models.CreateResponse{
		Status: "ok",
		Code:   result.Code,
	})
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, models.ErrorResponse{
		Status: "error",
		Error:  message,
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("JSONレスポンスの書き込みに失敗しました: %v", err)
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func loadDotEnv(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		return err
	}

	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		line = strings.TrimPrefix(line, "export ")
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}

		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		value = strings.Trim(value, "\"'")

		if key != "" && os.Getenv(key) == "" {
			if err := os.Setenv(key, value); err != nil {
				log.Printf("環境変数 %s の設定に失敗しました: %v", key, err)
			}
		}
	}

	return nil
}
