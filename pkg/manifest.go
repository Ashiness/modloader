package pkg

import (
	"encoding/json"
	"os"
)

type Manifest struct {
	Minecraft struct {
		Version    string `json:"version"`
		ModLoaders []struct {
			ID      string `json:"id"`
			Primary string `json:"primary"`
		} `json:"modLoaders"`
	} `json:"minecraft"`
	ManifestType    string `json:"manifestType"`
	ManifestVersion string `json:"manifestVersion"`
	Name            string `json:"name"`
	Version         string `json:"version"`
	Author          string `json:"author"`
	Files           []struct {
		ProjectID int  `json:"projectID"`
		FileID    int  `json:"fileID"`
		Required  bool `json:"required"`
	} `json:"files"`
	Overrides string `json:"overrides"`
}

type Mod struct {
	ProjectID int  `json:"projectID"`
	FileID    int  `json:"fileID"`
	Required  bool `json:"required"`
}

func ParseManifest(path string) (*Manifest, []Mod, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}

	var m Manifest
	if err = json.Unmarshal(data, &m); err != nil {
		return nil, nil, err
	}

	mods := make([]Mod, 0, len(m.Files))
	for _, f := range m.Files {
		mods = append(mods, Mod{
			ProjectID: f.ProjectID,
			FileID:    f.FileID,
			Required:  f.Required,
		})
	}

	return &m, mods, nil
}
