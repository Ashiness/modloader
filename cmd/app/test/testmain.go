package main

import (
	"fmt"
	"modloader/pkg"
)

func main() {
	err := pkg.DebugDownloadFromLinksFile("failed_mods.html", "./downloaded_mods", func(msg string) {
		fmt.Println(msg)
	})
	if err != nil {
		fmt.Println("Ошибка:", err)
	}
}
