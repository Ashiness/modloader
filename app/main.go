package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

func main() {
	fmt.Println("curseforge modloader")
	fmt.Println("")

	zipPath := readInput("Введите путь к zip архиву модпака: ")
	if zipPath == "" {
		fmt.Er
	}

}

func readInput(prompt string) string {
	reader := bufio.NewReader(os.Stdin)
	fmt.Print(prompt)
	text, _ := reader.ReadString('\n')
	return strings.TrimSpace(text)
}

func confirm(prompt string) bool {
	for {
		answer := strings.ToLower(readInput(prompt))
		switch answer {
		case "y", "yes", "д", "да":
			return true
		case "n", "no", "н", "нет":
			return false
		default:
			fmt.Println("Please type yes or no and then press enter:")
		}
	}
}
