package manifest

import (
	"encoding/json"
)

type Manifest struct {
	Minecraft struct {
		Version    string `json:"version"`
		ModLoaders []struct {
			ID      string `json:"id"`
			Primary bool   `json:"primary"`
		} `json:"modLoaders"`
	} `json:"minecraft"`
	ManifestType    string `json:"manifestType"`
	ManifestVersion int    `json:"manifestVersion"`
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
	ProjectID int `json:"projectID"`
	FileID    int `json:"fileID"`
}

func ParseManifestData(data []byte) ([]Mod, error) {
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	mods := make([]Mod, 0, len(m.Files))
	for _, f := range m.Files {
		if f.Required {
			mods = append(mods, Mod{
				ProjectID: f.ProjectID,
				FileID:    f.FileID,
			})
		}
	}
	return mods, nil
}
