package downloader

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"modloader/pkg/cache"
	"modloader/pkg/manifest"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/time/rate"
)

var apiLimiter = rate.NewLimiter(rate.Limit(60.0/60.0), 60)

type CurseForgeResponse struct {
	Data json.RawMessage `json:"data"`
}

type FailedMod struct {
	ProjectID   int
	FileID      int
	DownloadURL string
	Error       string
}

type ModInfoResponse struct {
	Data struct {
		ID                   int    `json:"id"`
		Slug                 string `json:"slug"`
		AllowModDistribution bool   `json:"allowModDistribution"`
		ClassID              int    `json:"classId"`
		Categories           []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
			Slug string `json:"slug"`
		} `json:"categories"`
	} `json:"data"`
}

const (
	cacheKeyModInfo = "modinfo:%d"
	cacheKeyDone    = "done:%d:%d"
)

func getModInfoCached(ctx context.Context, projectID int, apiKey string, client *http.Client, c cache.LRUCache) (*ModInfoResponse, error) {
	if c != nil {
		key := fmt.Sprintf(cacheKeyModInfo, projectID)
		if raw, ok := c.Get(key); ok {
			var info ModInfoResponse
			if err := json.Unmarshal([]byte(raw), &info); err == nil {
				return &info, nil
			}
			c.Remove(key)
		}
	}

	info, err := getModInfo(ctx, projectID, apiKey, client)
	if err != nil {
		return nil, err
	}

	if c != nil {
		if raw, err := json.Marshal(info); err == nil {
			c.Add(fmt.Sprintf(cacheKeyModInfo, projectID), string(raw))
		}
	}
	return info, nil
}

func getDownloadURL(ctx context.Context, projectID, fileID int, apiKey string, client *http.Client) (string, string, error) {
	if err := apiLimiter.Wait(ctx); err != nil {
		return "", "", err
	}

	url := fmt.Sprintf("https://api.curseforge.com/v1/mods/%d/files/%d/download-url", projectID, fileID)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("x-api-key", apiKey)

	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", "", err
	}

	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("api error: %s, body: %s", resp.Status, string(bodyBytes))
	}

	var cfResp struct {
		Data json.RawMessage `json:"data"`
	}
	if err = json.Unmarshal(bodyBytes, &cfResp); err != nil {
		return "", "", err
	}

	var dataStr string
	if err = json.Unmarshal(cfResp.Data, &dataStr); err == nil && dataStr != "" {
		if strings.HasPrefix(dataStr, "http://") || strings.HasPrefix(dataStr, "https://") {
			return dataStr, filepath.Base(dataStr), nil
		}
		return "", "", fmt.Errorf("curseforge api error: %s", dataStr)
	}

	var data struct {
		DownloadURL string `json:"downloadUrl"`
		FileName    string `json:"fileName"`
	}
	if err = json.Unmarshal(cfResp.Data, &data); err != nil {
		return "", "", fmt.Errorf("unexpected data format: %w (body: %s)", err, string(bodyBytes))
	}
	if data.DownloadURL == "" {
		return "", "", fmt.Errorf("download url not found (body: %s)", string(bodyBytes))
	}
	return data.DownloadURL, data.FileName, nil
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

func DownloadMods(ctx context.Context, mods []manifest.Mod, apiKey, modsDir string, c cache.LRUCache,
	progressCallback func(current, total int),
	logCallback func(msg string)) error {

	if logCallback == nil {
		logCallback = func(string) {}
	}

	httpClient := &http.Client{Timeout: 5 * time.Minute}

	total := len(mods)
	var failedMods []FailedMod
	var manualMods []FailedMod

	overridesDir := filepath.Dir(modsDir)

	for i, mod := range mods {
		if progressCallback != nil {
			progressCallback(i+1, total)
		}

		doneKey := fmt.Sprintf(cacheKeyDone, mod.ProjectID, mod.FileID)
		if c != nil {
			if relPath, ok := c.Get(doneKey); ok {
				fullPath := filepath.Join(overridesDir, relPath)
				if _, statErr := os.Stat(fullPath); statErr == nil {
					logCallback(fmt.Sprintf("Уже скачано ранее: %s", fullPath))
					continue
				}
				c.Remove(doneKey)
			}
		}

		logCallback(fmt.Sprintf("Обработка мода ProjectID=%d, FileID=%d", mod.ProjectID, mod.FileID))

		modInfo, err := getModInfoCached(ctx, mod.ProjectID, apiKey, httpClient, c)
		if err != nil {
			logCallback(fmt.Sprintf("Не удалось получить информацию о проекте: %v", err))
			failedMods = append(failedMods, FailedMod{
				ProjectID: mod.ProjectID,
				FileID:    mod.FileID,
				Error:     err.Error(),
			})
			continue
		}

		if !modInfo.Data.AllowModDistribution {
			logCallback(fmt.Sprintf("Скачивание запрещено автором для ProjectID=%d", mod.ProjectID))

			manualURL := fmt.Sprintf("https://www.curseforge.com/api/v1/mods/%d/files/%d/download", mod.ProjectID, mod.FileID)
			manualMods = append(manualMods, FailedMod{
				ProjectID:   mod.ProjectID,
				FileID:      mod.FileID,
				DownloadURL: manualURL,
				Error:       "distribution not allowed by author",
			})
			continue
		}

		logCallback(fmt.Sprintf("Получение ссылки для мода ProjectID=%d, FileID=%d", mod.ProjectID, mod.FileID))
		downloadURL, fileName, err := getDownloadURL(ctx, mod.ProjectID, mod.FileID, apiKey, httpClient)
		if err != nil {
			logCallback(fmt.Sprintf("Ошибка получения ссылки: %v", err))
			failedMods = append(failedMods, FailedMod{
				ProjectID:   mod.ProjectID,
				FileID:      mod.FileID,
				DownloadURL: fmt.Sprintf("https://www.curseforge.com/api/v1/mods/%d/files/%d/download", mod.ProjectID, mod.FileID),
				Error:       err.Error(),
			})
			continue
		}

		destDir := modsDir
		switch {
		case isShaderPack(modInfo):
			destDir = filepath.Join(overridesDir, "shaderpacks")
		case isResourcePack(modInfo):
			destDir = filepath.Join(overridesDir, "resourcepacks")
		default:
			ext := strings.ToLower(filepath.Ext(fileName))
			if ext == ".zip" {
				destDir = filepath.Join(overridesDir, "resourcepacks")
			} else if ext == "" {
				fileName += ".jar"
			}
		}

		destPath := filepath.Join(destDir, fileName)
		if _, statErr := os.Stat(destPath); statErr == nil {
			logCallback(fmt.Sprintf("Файл %s уже существует, пропускаем", fileName))
			if c != nil {
				if rel, relErr := filepath.Rel(overridesDir, destPath); relErr == nil {
					c.Add(doneKey, rel)
				}
			}
			continue
		}

		logCallback(fmt.Sprintf("Скачивание %s в %s", fileName, destDir))
		if err = downloadFile(downloadURL, destDir, fileName, httpClient); err != nil {
			logCallback(fmt.Sprintf("Ошибка скачивания %s: %v", fileName, err))
			failedMods = append(failedMods, FailedMod{
				ProjectID:   mod.ProjectID,
				FileID:      mod.FileID,
				DownloadURL: downloadURL,
				Error:       err.Error(),
			})
			continue
		}

		if c != nil {
			if rel, relErr := filepath.Rel(overridesDir, destPath); relErr == nil {
				c.Add(doneKey, rel)
			} else {
				c.Add(doneKey, destPath)
			}
		}
	}

	// Сохранение отчёта в формате HTML
	if len(failedMods) > 0 || len(manualMods) > 0 {
		var builder strings.Builder
		builder.WriteString("<!DOCTYPE html>\n<html>\n<head>\n<meta charset=\"UTF-8\">\n<title>Отчёт о скачивании модов</title>\n<style>\nbody { font-family: Arial, sans-serif; margin: 20px; }\nh1 { color: #333; }\nh2 { color: #555; }\ntable { border-collapse: collapse; width: 100%; margin-bottom: 20px; }\nth, td { border: 1px solid #ddd; padding: 8px; text-align: left; }\nth { background-color: #f2f2f2; }\na { color: #0066cc; text-decoration: none; }\na:hover { text-decoration: underline; }\n</style>\n</head>\n<body>\n")

		builder.WriteString("<h1>Отчёт о скачивании модов</h1>\n")

		if len(failedMods) > 0 {
			builder.WriteString("<h2>Не удалось скачать автоматически</h2>\n")
			builder.WriteString("<table>\n<tr><th>ProjectID</th><th>FileID</th><th>URL</th><th>Ошибка</th></tr>\n")
			for _, fm := range failedMods {
				builder.WriteString(fmt.Sprintf("<tr><td>%d</td><td>%d</td>", fm.ProjectID, fm.FileID))
				if fm.DownloadURL != "" {
					builder.WriteString(fmt.Sprintf("<td><a href=\"%s\">%s</a></td>", fm.DownloadURL, fm.DownloadURL))
				} else {
					builder.WriteString("<td></td>")
				}
				builder.WriteString(fmt.Sprintf("<td>%s</td></tr>\n", fm.Error))
			}
			builder.WriteString("</table>\n")
		}

		if len(manualMods) > 0 {
			builder.WriteString("<h2>Моды, которые нужно скачать вручную</h2>\n")
			builder.WriteString("<table>\n<tr><th>ProjectID</th><th>FileID</th><th>Страница для скачивания</th><th>Причина</th></tr>\n")
			for _, fm := range manualMods {
				builder.WriteString(fmt.Sprintf("<tr><td>%d</td><td>%d</td>", fm.ProjectID, fm.FileID))
				if fm.DownloadURL != "" {
					builder.WriteString(fmt.Sprintf("<td><a href=\"%s\">%s</a></td>", fm.DownloadURL, fm.DownloadURL))
				} else {
					builder.WriteString("<td></td>")
				}
				builder.WriteString(fmt.Sprintf("<td>%s</td></tr>\n", fm.Error))
			}
			builder.WriteString("</table>\n")
		}

		builder.WriteString("</body>\n</html>")

		reportPath := "failed_mods.html"
		if err := os.WriteFile(reportPath, []byte(builder.String()), 0644); err != nil {
			logCallback(fmt.Sprintf("Не удалось записать файл %s: %v", reportPath, err))
		} else {
			logCallback(fmt.Sprintf("Отчёт сохранён в %s", reportPath))
		}
	}

	return nil
}

func getModInfo(ctx context.Context, projectID int, apiKey string, client *http.Client) (*ModInfoResponse, error) {
	url := fmt.Sprintf("https://api.curseforge.com/v1/mods/%d", projectID)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("x-api-key", apiKey)

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("mod info api error: %s, body: %s", resp.Status, string(body))
	}

	var modInfo ModInfoResponse
	if err := json.NewDecoder(resp.Body).Decode(&modInfo); err != nil {
		return nil, err
	}
	return &modInfo, nil
}

func isShaderPack(mod *ModInfoResponse) bool {
	if mod.Data.ClassID == 6552 || mod.Data.ClassID == 14 {
		return true
	}
	for _, cat := range mod.Data.Categories {
		slug := strings.ToLower(cat.Slug)
		name := strings.ToLower(cat.Name)
		if slug == "shaders" || slug == "shader-packs" || slug == "shaderpacks" ||
			name == "shaders" || name == "shader packs" || name == "shaderpacks" {
			return true
		}
	}
	return false
}

func isResourcePack(mod *ModInfoResponse) bool {
	if mod.Data.ClassID == 12 {
		return true
	}
	for _, cat := range mod.Data.Categories {
		slug := strings.ToLower(cat.Slug)
		name := strings.ToLower(cat.Name)
		if slug == "resource-packs" || slug == "resourcepacks" ||
			name == "resource packs" || name == "resourcepacks" {
			return true
		}
	}
	return false
}
