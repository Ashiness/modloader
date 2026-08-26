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
	Data json.RawMessage `json:"data"`
}

type FailedMod struct {
	ProjectID   int
	FileID      int
	DownloadURL string // может быть пустым, если не удалось получить ссылку
	Error       string
}

type ModInfoResponse struct {
	Data struct {
		ID                   int    `json:"id"`
		Slug                 string `json:"slug"`
		AllowModDistribution bool   `json:"allowModDistribution"`
	} `json:"data"`
}

// getDownloadURL получает прямую ссылку на скачивание файла через CurseForge API.
// Возвращает URL и имя файла.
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

	// Обработка случая, когда data – строка
	var dataStr string
	if err = json.Unmarshal(cfResp.Data, &dataStr); err == nil && dataStr != "" {
		if strings.HasPrefix(dataStr, "http://") || strings.HasPrefix(dataStr, "https://") {
			return dataStr, filepath.Base(dataStr), nil
		}
		return "", "", fmt.Errorf("curseforge api error: %s", dataStr)
	}

	// Обработка, когда data – объект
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

// downloadFile скачивает файл по указанному URL в заданную директорию с перезаписью.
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

// DownloadMods скачивает все переданные моды, проверяя разрешение на скачивание через API.
// Если скачивание запрещено автором, мод добавляется в список для ручного скачивания
// и формируется ссылка на страницу мода.
// В конце создаёт отчёт failed_mods.txt с ошибками и ручными ссылками.
func DownloadMods(ctx context.Context, mods []Mod, apiKey, modsDir string,
	progressCallback func(current, total int),
	logCallback func(msg string)) error {

	if logCallback == nil {
		logCallback = func(string) {}
	}

	httpClient := &http.Client{Timeout: 5 * time.Minute}

	total := len(mods)
	var failedMods []FailedMod
	var manualMods []FailedMod

	for i, mod := range mods {
		if progressCallback != nil {
			progressCallback(i+1, total)
		}

		logCallback(fmt.Sprintf("Обработка мода ProjectID=%d, FileID=%d", mod.ProjectID, mod.FileID))

		// Получаем информацию о проекте
		modInfo, err := getModInfo(ctx, mod.ProjectID, apiKey, httpClient)
		if err != nil {
			logCallback(fmt.Sprintf("Не удалось получить информацию о проекте: %v", err))
			failedMods = append(failedMods, FailedMod{
				ProjectID: mod.ProjectID,
				FileID:    mod.FileID,
				Error:     err.Error(),
			})
			continue
		}

		// Проверяем флаг allowModDistribution
		if !modInfo.Data.AllowModDistribution {
			logCallback(fmt.Sprintf("Скачивание запрещено автором для ProjectID=%d", mod.ProjectID))

			manualURL := ""
			if modInfo.Data.Slug != "" {
				manualURL = fmt.Sprintf("https://www.curseforge.com/minecraft/mc-mods/%s/files/%d", modInfo.Data.Slug, mod.FileID)
			} else {
				manualURL = fmt.Sprintf("https://www.curseforge.com/minecraft/mc-mods?projectID=%d", mod.ProjectID)
			}

			manualMods = append(manualMods, FailedMod{
				ProjectID:   mod.ProjectID,
				FileID:      mod.FileID,
				DownloadURL: manualURL,
				Error:       "distribution not allowed by author",
			})
			continue
		}

		// Если разрешено, получаем прямую ссылку и скачиваем
		logCallback(fmt.Sprintf("Получение ссылки для мода ProjectID=%d, FileID=%d", mod.ProjectID, mod.FileID))
		downloadURL, fileName, err := getDownloadURL(ctx, mod.ProjectID, mod.FileID, apiKey, httpClient)
		if err != nil {
			logCallback(fmt.Sprintf("Ошибка получения ссылки: %v", err))
			failedMods = append(failedMods, FailedMod{
				ProjectID: mod.ProjectID,
				FileID:    mod.FileID,
				Error:     err.Error(),
			})
			continue
		}

		// Добавляем расширение .jar, если его нет
		if ext := strings.ToLower(filepath.Ext(fileName)); ext != ".jar" {
			fileName += ".jar"
		}

		logCallback(fmt.Sprintf("Скачивание %s", fileName))
		if err := downloadFile(downloadURL, modsDir, fileName, httpClient); err != nil {
			logCallback(fmt.Sprintf("Ошибка скачивания %s: %v", fileName, err))
			failedMods = append(failedMods, FailedMod{
				ProjectID:   mod.ProjectID,
				FileID:      mod.FileID,
				DownloadURL: downloadURL,
				Error:       err.Error(),
			})
			continue
		}
	}

	// Сохранение отчёта
	if len(failedMods) > 0 || len(manualMods) > 0 {
		var builder strings.Builder
		builder.WriteString("Не удалось скачать автоматически:\n")
		builder.WriteString("================================\n\n")
		for _, fm := range failedMods {
			builder.WriteString(fmt.Sprintf("ProjectID: %d, FileID: %d\n", fm.ProjectID, fm.FileID))
			if fm.DownloadURL != "" {
				builder.WriteString(fmt.Sprintf("URL: %s\n", fm.DownloadURL))
			}
			builder.WriteString(fmt.Sprintf("Ошибка: %s\n\n", fm.Error))
		}

		if len(manualMods) > 0 {
			builder.WriteString("\nМоды, которые нужно скачать вручную:\n")
			builder.WriteString("====================================\n\n")
			for _, fm := range manualMods {
				builder.WriteString(fmt.Sprintf("ProjectID: %d, FileID: %d\n", fm.ProjectID, fm.FileID))
				builder.WriteString(fmt.Sprintf("Страница для скачивания: %s\n", fm.DownloadURL))
				builder.WriteString(fmt.Sprintf("Причина: %s\n\n", fm.Error))
			}
		}

		// Сохраняем файл рядом с main.go (текущая директория)
		reportPath := "failed_mods.txt"
		if err := os.WriteFile(reportPath, []byte(builder.String()), 0644); err != nil {
			logCallback(fmt.Sprintf("Не удалось записать файл %s: %v", reportPath, err))
		} else {
			logCallback(fmt.Sprintf("Отчёт сохранён в %s", reportPath))
		}
	}

	return nil
}

// getModInfo получает информацию о проекте (моде) с флагом allowModDistribution и slug.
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
