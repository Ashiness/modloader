package main

import (
	"fmt"
	"modloader/pkg"
)

func main() {
	pkg.Gui()

	targetFiles := []string{"manifest.json", "modlist.html"}

	contents, err := pkg.Unzip("archive.zip", "./output/overrides", targetFiles)
	if err != nil {
		fmt.Println(err)
		return
	}

	for path, data := range contents {
		fmt.Printf("%s: %d\n", path, len(data))
	}
}
