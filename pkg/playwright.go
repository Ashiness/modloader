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

	htmlBytes, err := os.ReadFile(reportPath)
	if err != nil {
		return fmt.Errorf("failed to read report: %w", err)
	}
	html := string(htmlBytes)

	re := regexp.MustCompile(`<a href="([^"]+)"`)
	matches := re.FindAllStringSubmatch(html, -1)
	if len(matches) == 0 {
		logCallback("нет ссылок в отчёте")
		return nil
	}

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

	ctx, err := browser.NewContext(playwright.BrowserNewContextOptions{
		AcceptDownloads: playwright.Bool(true),
	})
	if err != nil {
		return fmt.Errorf("failed to create context: %w", err)
	}
	defer ctx.Close()

	page, err := ctx.NewPage()
	if err != nil {
		return fmt.Errorf("failed to create page: %w", err)
	}
	defer page.Close()

	for i, link := range matches {
		url := link[1]
		if !strings.Contains(url, "curseforge.com") {
			continue
		}

		logCallback(fmt.Sprintf("[%d/%d] Обработка ссылки: %s", i+1, len(matches), url))

		if _, err = page.Goto(url, playwright.PageGotoOptions{
			WaitUntil: playwright.WaitUntilStateDomcontentloaded,
			Timeout:   playwright.Float(30000),
		}); err != nil {
			logCallback(fmt.Sprintf("Ошибка перехода: %v", err))
			continue
		}

		downloadBtn := page.Locator("text=Download")
		if err = downloadBtn.WaitFor(playwright.LocatorWaitForOptions{
			State:   playwright.WaitForSelectorStateVisible,
			Timeout: playwright.Float(15000),
		}); err != nil {
			logCallback(fmt.Sprintf("Кнопка скачивания не найдена: %v", err))
			continue
		}

		downloadCh := make(chan playwright.Download)
		page.OnDownload(func(d playwright.Download) {
			downloadCh <- d
		})

		if err = downloadBtn.Click(); err != nil {
			logCallback(fmt.Sprintf("Ошибка клика: %v", err))
			continue
		}

		var download playwright.Download
		select {
		case d := <-downloadCh:
			download = d
		case <-time.After(30 * time.Second):
			logCallback("Таймаут ожидания загрузки")
			continue
		}

		fileName := download.SuggestedFilename()
		if fileName == "" {
			fileName = filepath.Base(url)
		}

		if idx := strings.Index(fileName, "?"); idx != -1 {
			fileName = fileName[:idx]
		}

		destPath := filepath.Join(modsDir, fileName)

		if err = download.SaveAs(destPath); err != nil {
			logCallback(fmt.Sprintf("ОШибка сохранения файла: %v", err))
			continue
		}

		logCallback(fmt.Sprintf("Успешно скачано: %s", fileName))
	}

	logCallback("Обработка ссылок завершена")
	return nil
}
