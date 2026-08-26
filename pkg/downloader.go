package pkg

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/time/rate"
)

var apiLimiter = rate.NewLimiter(rate.Limit(60.0/60.0), 60)

type CurseForgeResponse struct {
	Data struct {
		DownloadURL string `json:"downloadUrl"`
		FileName    string `json:"fileName"`
	} `json:"data"`
}

func getDownloadURL(ctx context.Context, projectID, fileID int, apiKey string, client *http.Client) (downloadURL, fileName string, err error) {
	if err = apiLimiter.Wait(ctx); err != nil {
		return "", "", err
	}

	url := fmt.Sprintf("https://api.curseforge.com/v1/mods/%d/files/%d/download-url", projectID, fileID)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Add("x-api-key", apiKey)

	client = &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", "", fmt.Errorf("api error: %s, body: %s", resp.Status, string(body))
	}

	var cfResp CurseForgeResponse
	if err = json.NewDecoder(resp.Body).Decode(&cfResp); err != nil {
		return "", "", err
	}
	if cfResp.Data.DownloadURL == "" {
		return "", "", fmt.Errorf("download url not found")
	}
	return cfResp.Data.DownloadURL, cfResp.Data.FileName, nil
}

func downloadFile(url, destDir, fileName string, client *http.Client) error {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}

	if fileName == "" {
		fileName = filepath.Base(url)
	}
	destPath := filepath.Join(destDir, fileName)

	out, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := out.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()

	client = &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		os.Remove(destPath)
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		os.Remove(destPath)
		return fmt.Errorf("download error: %s", resp.Status)
	}

	_, err = io.Copy(out, resp.Body)
	if err != nil {
		os.Remove(destPath)
		return err
	}
	return nil
}

func DownloadMods(ctx context.Context, mods []Mod, apiKey, modsDir string, progressCallback func(current, total int), logCallback func(msg string)) error {

	if logCallback == nil {
		logCallback = func(string) {}
	}

	httpClient := &http.Client{Timeout: 5 * time.Minute}

	total := len(mods)
	for i, mod := range mods {
		if progressCallback != nil {
			progressCallback(i+1, total)
		}

		logCallback(fmt.Sprintf("Получение ссылки для мода ProjectID=%d, FileID=%d", mod.ProjectID, mod.FileID))
		downloadURL, fileName, err := getDownloadURL(ctx, mod.ProjectID, mod.FileID, apiKey, httpClient)
		if err != nil {
			return fmt.Errorf("failed to get download URL for project %d, file %d: %w", mod.ProjectID, mod.FileID, err)
		}

		if ext := strings.ToLower(filepath.Ext(fileName)); ext != ".jar" {
			fileName += ".jar"
		}

		logCallback(fmt.Sprintf("Скачивание %s", fileName))
		if err = downloadFile(downloadURL, modsDir, fileName, httpClient); err != nil {
			return fmt.Errorf("download error %s: %w", fileName, err)
		}
	}
	return nil
}
