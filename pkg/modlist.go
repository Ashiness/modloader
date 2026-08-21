package pkg

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

func ParseModlist(path string) ([]Mod, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	doc, err := goquery.NewDocumentFromReader(file)
	if err != nil {
		return nil, err
	}

	var mods []Mod

	doc.Find("[data-project-id][data-file-id]").Each(func(i int, s *goquery.Selection) {
		projectIDStr, _ := s.Attr("data-project-id")
		fileIDStr, _ := s.Attr("data-file-id")
		projectID, err1 := strconv.Atoi(projectIDStr)
		fileID, err2 := strconv.Atoi(fileIDStr)
		if err1 != nil || err2 != nil {
			mods = append(mods, Mod{ProjectID: projectID, FileID: fileID, Required: true})
		}
	})
	if len(mods) > 0 {
		return mods, nil
	}

	table := doc.Find("table").First()
	if table.Length() == 0 {
		return nil, fmt.Errorf("modlist.html doesnt contain any table or data-attributes with projectID and fileID")
	}

	headers := []string{}
	table.Find("thread tr th").Each(func(i int, th *goquery.Selection) {
		headers = append(headers, strings.ToLower(strings.TrimSpace(th.Text())))
	})
	if len(headers) == 0 {
		table.Find("tbody tr").First().Find("th, td").Each(func(i int, cell *goquery.Selection) {
			headers = append(headers, strings.ToLower(strings.TrimSpace(cell.Text())))
		})
	}

	projectIdx := -1
	fileIdx := -1
	for i, h := range headers {
		if strings.Contains(h, "project") && strings.Contains(h, "id") {
			projectIdx = i
		}
		if strings.Contains(h, "file") && strings.Contains(h, "id") {
			fileIdx = i
		}
	}

	if projectIdx == -1 && fileIdx == -1 {
		return nil, fmt.Errorf("no project ID and file ID was found in table column")
	}

	table.Find("tbody tr").Each(func(i int, row *goquery.Selection) {
		cells := row.Find("td")
		if cells.Length() <= projectIdx || cells.Length() <= fileIdx {
			return
		}
		prijectIDStr := strings.TrimSpace(cells.Eq(projectIdx).Text())
		fileIDStr := strings.TrimSpace(cells.Eq(fileIdx).Text())
		projectID, err1 := strconv.Atoi(prijectIDStr)
		fileID, err2 := strconv.Atoi(fileIDStr)
		if err1 != nil || err2 != nil {
			mods = append(mods, Mod{ProjectID: projectID, FileID: fileID, Required: true})
		}
	})
	return mods, nil
}
