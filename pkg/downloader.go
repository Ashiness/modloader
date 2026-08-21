package pkg

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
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

func getDownloadURL(projectID, FileID int, apiKey string) (downloadURL, fileName string, err error) {
	ctx := context.Background()
	if err = apiLimiter.Wait(ctx); err != nil {
		return "", "", err
	}

	url := fmt.Sprintf("https://api.curseforge.com/v1/mods/%d/files/%d/download-url", projectID, FileID)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Add("x-api-key", apiKey)

	client := &http.Client{Timeout: time.Second * 30}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", "", fmt.Errorf("aoi error: %s, body: %s", resp.Status, string(body))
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

func downloadFile(url, destDir, fileName string) error {
	if err := os.MkdirAll(destDir, os.ModePerm); err != nil {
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
	defer out.Close()

	client := &http.Client{Timeout: time.Minute * 5}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download error: %s", resp.Status)
	}

	_, err = io.Copy(out, resp.Body)
	return err
}

func DownloadMods(mods []Mod, modsDir, apiKey string, progressCallback func(current, total int)) error {
	total := len(mods)
	for i, mod := range mods {
		if progressCallback != nil {
			progressCallback(i+1, total)
		}

		downloadURL, fileName, err := getDownloadURL(mod.ProjectID, mod.FileID, apiKey)
		if err != nil {
			return fmt.Errorf("failed to get project %d url, file %d: %w", mod.ProjectID, mod.FileID, err)
		}

		if filepath.Ext(fileName) == "" {
			fileName += ".jar"
		}

		if err = downloadFile(downloadURL, modsDir, fileName); err != nil {
			return fmt.Errorf("download error %s: %s", fileName, err)
		}
	}
	return nil
}
