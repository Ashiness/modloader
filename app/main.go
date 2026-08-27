package main

import (
	"bufio"
	"context"
	"fmt"
	"modloader/config"
	"modloader/pkg"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	const defaultConfigPath = "config.json"
	configPath := defaultConfigPath
	reader := bufio.NewReader(os.Stdin)

	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			fmt.Println("Config file not found.")
			for {
				fmt.Print("Enter path to config file (or press Enter to enter data manually): ")
				input, _ := reader.ReadString('\n')
				input = strings.TrimSpace(input)
				if input == "" {
					cfg = nil
					break
				}
				cfg, err = config.LoadConfig(input)
				if err != nil {
					configPath = input
					fmt.Printf("Config loaded from %s\n", configPath)
					break
				}
				fmt.Printf("Error loading config from %s: %v\n", input, err)
				fmt.Println("please try again or press Enter to enter manually.")
			}
		} else {
			fmt.Printf("Error loading config: %v\n", err)
			os.Exit(1)
		}
	}

	if cfg == nil {
		cfg = &config.Config{}
	}

	if cfg.ArchivePath != "" {
		fmt.Printf("Path to modpack archive [%s]: ", cfg.ArchivePath)
	} else {
		fmt.Print("Path to modpack archive: ")
	}
	archiveInput, _ := reader.ReadString('\n')
	archiveInput = strings.TrimSpace(archiveInput)
	if archiveInput == "" {
		archiveInput = cfg.ArchivePath
	}
	if archiveInput == "" {
		fmt.Println("Archive path is required")
		os.Exit(1)
	}
	cfg.ArchivePath = archiveInput

	if cfg.OverridesDir != "" {
		fmt.Printf("Output directory for overrides [%s]: ", cfg.OverridesDir)
	} else {
		fmt.Print("Output directory for overrides: ")
	}
	overridesInput, _ := reader.ReadString('\n')
	overridesInput = strings.TrimSpace(overridesInput)
	if overridesInput == "" {
		overridesInput = cfg.OverridesDir
	}
	if overridesInput == "" {
		fmt.Println("Output directory is required")
		os.Exit(1)
	}
	cfg.OverridesDir = overridesInput

	if cfg.ApiKey != "" {
		fmt.Printf("CurseForge API key [%s]: ", maskKey(cfg.ApiKey))
	} else {
		fmt.Print("CurseForge API key: ")
	}
	keyInput, _ := reader.ReadString('\n')
	keyInput = strings.TrimSpace(keyInput)
	if keyInput == "" {
		keyInput = cfg.ApiKey
	}
	if keyInput == "" {
		fmt.Println("API key is required")
		os.Exit(1)
	}
	cfg.ApiKey = keyInput

	if err = config.SaveConfig(configPath, cfg); err != nil {
		fmt.Printf("Warning: failed to save config to %s: %v\n", configPath, err)
	} else {
		fmt.Printf("Saved config to %s\n", configPath)
	}

	if err = pkg.EnsurePlaywrightInstalled(nil); err != nil {
		fmt.Printf("Ошибка установки Playwright: %v\n", err)
		os.Exit(1)
	}

	if err = processModpack(ctx, cfg.ArchivePath, cfg.OverridesDir, cfg.ApiKey); err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("Done!")
}

func maskKey(key string) string {
	if len(key) <= 4 {
		return "****"
	}
	return "****" + key[len(key)-4:]
}

func processModpack(ctx context.Context, archivePath, overridesDir, apiKey string) error {
	targetFiles := []string{"manifest.json", "modlist.html"}

	readFiles, err := pkg.Unzip(archivePath, overridesDir, targetFiles)
	if err != nil {
		return fmt.Errorf("unzip failed: %w", err)
	}

	var mods []pkg.Mod
	for name, data := range readFiles {
		if filepath.Base(name) == "manifest.json" {
			mods, err = pkg.ParseManifestData(data)
			if err != nil {
				return fmt.Errorf("failed to parse manifest.json: %w", err)
			}
			break
		}
	}

	if mods == nil {
		for name, data := range readFiles {
			if filepath.Base(name) == "modlist.html" {
				mods, err = pkg.ParseModlistData(data)
				if err != nil {
					return fmt.Errorf("failed to parse modlist.html: %w", err)
				}
				break
			}
		}
	}
	if mods == nil {
		return fmt.Errorf("neither manifest.json nor modlist.html found in archive")
	}

	if len(mods) == 0 {
		fmt.Println("No mods to download")
		return nil
	}

	modsDir := filepath.Join(overridesDir, "mods")

	logCallback := func(msg string) {
		fmt.Println(msg)
	}
	progressCallback := func(current, total int) {
		fmt.Printf("downloading %d/%d mods...\n", current, total)
	}

	if err = pkg.DownloadMods(ctx, mods, apiKey, modsDir, progressCallback, logCallback); err != nil {
		return fmt.Errorf("failed to download mods: %w", err)
	}

	const reportPath = "failed_mods.html"
	if _, statErr := os.Stat(reportPath); statErr == nil {
		logCallback("Обнаружен отчёт о неудачных загрузках, запускаю дополнительное скачивание через браузер...")
		if err = pkg.DownloadRemainingModsWithPlaywright(reportPath, modsDir, logCallback); err != nil {
			logCallback(fmt.Sprintf("Ошибка при дополнительном скачивании: %v", err))
		}
	}
	return nil
}
