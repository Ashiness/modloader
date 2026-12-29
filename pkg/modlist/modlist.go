package modlist

import (
	"bytes"
	"fmt"
	"modloader/pkg/manifest"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

func ParseModlistData(data []byte) ([]manifest.Mod, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var mods []manifest.Mod

	doc.Find("[data-project-id][data-file-id]").Each(func(i int, s *goquery.Selection) {
		projectIDStr, ok1 := s.Attr("data-project-id")
		fileIDStr, ok2 := s.Attr("data-file-id")
		if !ok1 || !ok2 {
			return
		}
		projectID, err1 := strconv.Atoi(projectIDStr)
		fileID, err2 := strconv.Atoi(fileIDStr)
		if err1 == nil && err2 == nil {
			mods = append(mods, manifest.Mod{ProjectID: projectID, FileID: fileID})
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
	table.Find("thead tr th").Each(func(i int, th *goquery.Selection) {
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

	if projectIdx == -1 || fileIdx == -1 {
		return nil, fmt.Errorf("table does not contain required columns (project ID and file ID)")
	}

	table.Find("tbody tr").Each(func(i int, row *goquery.Selection) {
		cells := row.Find("td")
		if cells.Length() <= projectIdx || cells.Length() <= fileIdx {
			return
		}
		projectIDStr := strings.TrimSpace(cells.Eq(projectIdx).Text())
		fileIDStr := strings.TrimSpace(cells.Eq(fileIdx).Text())
		projectID, err1 := strconv.Atoi(projectIDStr)
		fileID, err2 := strconv.Atoi(fileIDStr)
		if err1 == nil && err2 == nil {
			mods = append(mods, manifest.Mod{ProjectID: projectID, FileID: fileID})
		}
	})

	return mods, nil
}
