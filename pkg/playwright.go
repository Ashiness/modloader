package pkg

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/mxschmitt/playwright-go"
)

func DownloadRemainingModsWithPlaywright(reportPath, modsDir string, logCallback func(string)) error {
	if logCallback == nil {
		logCallback = func(string) {}
	}

	// Читаем HTML-отчёт
	htmlBytes, err := os.ReadFile(reportPath)
	if err != nil {
		return fmt.Errorf("failed to read report: %w", err)
	}
	html := string(htmlBytes)

	// Извлекаем все ссылки <a href="...">
	re := regexp.MustCompile(`<a href="([^"]+)"`)
	matches := re.FindAllStringSubmatch(html, -1)
	if len(matches) == 0 {
		logCallback("нет ссылок в отчёте")
		return nil
	}

	// Запускаем Playwright (браузер уже установлен)
	pw, err := playwright.Run()
	if err != nil {
		return fmt.Errorf("failed to launch playwright: %w", err)
	}
	defer pw.Stop()

	browser, err := pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
		Headless: playwright.Bool(true),
	})
	if err != nil {
		return fmt.Errorf("failed to launch Chromium: %w", err)
	}
	defer browser.Close()

	context, err := browser.NewContext(playwright.BrowserNewContextOptions{
		AcceptDownloads: playwright.Bool(true),
	})
	if err != nil {
		return fmt.Errorf("failed to create browser context: %w", err)
	}
	defer context.Close()

	page, err := context.NewPage()
	if err != nil {
		return fmt.Errorf("failed to create page: %w", err)
	}
	defer page.Close()

	// Канал для событий загрузки
	downloadCh := make(chan playwright.Download, 1)
	page.OnDownload(func(d playwright.Download) {
		downloadCh <- d
	})

	for i, match := range matches {
		url := match[1]
		if !strings.Contains(url, "curseforge.com") {
			continue
		}

		logCallback(fmt.Sprintf("[%d/%d] Обработка: %s", i+1, len(matches), url))

		if _, err = page.Goto(url, playwright.PageGotoOptions{
			WaitUntil: playwright.WaitUntilStateDomcontentloaded,
			Timeout:   playwright.Float(30000),
		}); err != nil {
			logCallback(fmt.Sprintf("Ошибка перехода: %v", err))
			continue
		}

		// Ищем ссылку для скачивания (обычно ведёт на /api/v1/mods/.../download)
		downloadLink := page.Locator("a[href*='/download']").First()
		if err = downloadLink.WaitFor(playwright.LocatorWaitForOptions{
			State:   playwright.WaitForSelectorStateVisible,
			Timeout: playwright.Float(10000),
		}); err != nil {
			logCallback("Ссылка для скачивания не найдена, пропуск")
			continue
		}

		// Получаем href
		href, err := downloadLink.GetAttribute("href")
		if err != nil {
			logCallback("Не удалось получить href")
			continue
		}

		// Если href относительный, делаем абсолютный
		if strings.HasPrefix(href, "/") {
			href = "https://www.curseforge.com" + href
		}

		logCallback(fmt.Sprintf("Найдена ссылка для скачивания: %s", href))

		// Переходим по ссылке для инициации загрузки
		if _, err = page.Goto(href, playwright.PageGotoOptions{
			WaitUntil: playwright.WaitUntilStateDomcontentloaded,
			Timeout:   playwright.Float(30000),
		}); err != nil {
			logCallback(fmt.Sprintf("Ошибка перехода по ссылке скачивания: %v", err))
			continue
		}

		// Ждём событие загрузки
		var download playwright.Download
		select {
		case d := <-downloadCh:
			download = d
		case <-time.After(15 * time.Second):
			logCallback("Таймаут ожидания загрузки")
			continue
		}

		// Получаем имя файла
		fileName := download.SuggestedFilename()
		if fileName == "" {
			fileName = filepath.Base(url)
		}
		if idx := strings.Index(fileName, "?"); idx != -1 {
			fileName = fileName[:idx]
		}

		destPath := filepath.Join(modsDir, fileName)

		if err = download.SaveAs(destPath); err != nil {
			logCallback(fmt.Sprintf("Ошибка сохранения: %v", err))
			continue
		}

		logCallback(fmt.Sprintf("Успешно скачано: %s", fileName))
	}

	logCallback("Обработка ссылок завершена")
	return nil
}

// EnsurePlaywrightInstalled устанавливает браузер Chromium, если он ещё не установлен.
// Вызывается из main перед использованием Playwright.
func EnsurePlaywrightInstalled(logCallback func(string)) error {
	if logCallback == nil {
		logCallback = func(string) {}
	}
	logCallback("Проверка/установка браузера Chromium...")
	return playwright.Install(&playwright.RunOptions{
		Browsers: []string{"chromium"},
	})
}

// DebugDownloadFromLinksFile скачивает моды по ссылкам из файла.
// Подходит для отладки: не требует чтения манифеста, просто обрабатывает список ссылок.
// Параметры:
//   - linksPath: путь к файлу, содержащему ссылки (HTML или обычный текст).
//   - modsDir: директория для сохранения скачанных файлов.
//   - logCallback: функция логирования (может быть nil).
func DebugDownloadFromLinksFile(linksPath, modsDir string, logCallback func(string)) error {
	if logCallback == nil {
		logCallback = func(string) {}
	}

	data, err := os.ReadFile(linksPath)
	if err != nil {
		return fmt.Errorf("failed to read links file: %w", err)
	}
	content := string(data)

	// Извлекаем все ссылки (href или просто URL)
	re := regexp.MustCompile(`(https?://[^\s"'<>]+)`)
	matches := re.FindAllString(content, -1)
	if len(matches) == 0 {
		logCallback("Ссылки не найдены")
		return nil
	}

	// Запуск Playwright
	pw, err := playwright.Run()
	if err != nil {
		return fmt.Errorf("failed to launch playwright: %w", err)
	}
	defer pw.Stop()

	browser, err := pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{
		Headless: playwright.Bool(true),
	})
	if err != nil {
		return fmt.Errorf("failed to launch Chromium: %w", err)
	}
	defer browser.Close()

	context, err := browser.NewContext(playwright.BrowserNewContextOptions{
		AcceptDownloads: playwright.Bool(true),
	})
	if err != nil {
		return fmt.Errorf("failed to create context: %w", err)
	}
	defer context.Close()

	page, err := context.NewPage()
	if err != nil {
		return fmt.Errorf("failed to create page: %w", err)
	}
	defer page.Close()

	downloadCh := make(chan playwright.Download, 1)
	page.OnDownload(func(d playwright.Download) {
		downloadCh <- d
	})

	for i, link := range matches {
		// Отфильтровываем только CurseForge
		if !strings.Contains(link, "curseforge.com") {
			continue
		}

		logCallback(fmt.Sprintf("[%d/%d] Обработка: %s", i+1, len(matches), link))

		// Если ссылка уже содержит '/download' – используем её напрямую
		finalURL := link
		if !strings.Contains(link, "/download") {
			// Переходим на страницу, чтобы найти ссылку для скачивания
			if _, err := page.Goto(link, playwright.PageGotoOptions{
				WaitUntil: playwright.WaitUntilStateDomcontentloaded,
				Timeout:   playwright.Float(30000),
			}); err != nil {
				logCallback(fmt.Sprintf("Ошибка перехода: %v", err))
				continue
			}

			downloadLink := page.Locator("a[href*='/download']").First()
			if err := downloadLink.WaitFor(playwright.LocatorWaitForOptions{
				State:   playwright.WaitForSelectorStateVisible,
				Timeout: playwright.Float(10000),
			}); err != nil {
				logCallback("Ссылка для скачивания не найдена, пропуск")
				continue
			}
			href, err := downloadLink.GetAttribute("href")
			if err != nil {
				logCallback("Не удалось получить href")
				continue
			}
			if strings.HasPrefix(href, "/") {
				finalURL = "https://www.curseforge.com" + href
			} else {
				finalURL = href
			}
		}

		logCallback(fmt.Sprintf("Используем ссылку: %s", finalURL))

		// Переходим по ссылке скачивания
		if _, err := page.Goto(finalURL, playwright.PageGotoOptions{
			WaitUntil: playwright.WaitUntilStateDomcontentloaded,
			Timeout:   playwright.Float(30000),
		}); err != nil {
			logCallback(fmt.Sprintf("Ошибка перехода по ссылке скачивания: %v", err))
			continue
		}

		// Ждём событие загрузки
		var download playwright.Download
		select {
		case d := <-downloadCh:
			download = d
		case <-time.After(20 * time.Second):
			logCallback("Таймаут ожидания загрузки")
			continue
		}

		fileName := download.SuggestedFilename()
		if fileName == "" {
			fileName = filepath.Base(finalURL)
		}
		if idx := strings.Index(fileName, "?"); idx != -1 {
			fileName = fileName[:idx]
		}

		destPath := filepath.Join(modsDir, fileName)
		if err := download.SaveAs(destPath); err != nil {
			logCallback(fmt.Sprintf("Ошибка сохранения: %v", err))
			continue
		}
		logCallback(fmt.Sprintf("Успешно скачано: %s", fileName))
	}

	logCallback("Обработка ссылок завершена")
	return nil
}
