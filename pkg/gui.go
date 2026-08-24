package pkg

import (
	"log"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"github.com/sqweek/dialog"
)

type MyMainWindows struct {
	*walk.MainWindow

	zipPathEdit   *walk.LineEdit
	destDirEdit   *walk.LineEdit
	apiKeyDirEdit *walk.LineEdit
	manifestRadio *walk.RadioButton
	modlistRadio  *walk.RadioButton
	progressBar   *walk.ProgressBar
	logEdit       *walk.TextEdit
	startButton   *walk.PushButton
}

func runGUI() {
	mw := &MyMainWindows{}

	if err := (MainWindow{
		AssignTo: &mw.MainWindow,
		Title:    "Minecraft Mod Loader",
		MinSize:  Size{650, 450},
		Layout:   VBox{MarginsZero: true},
		Children: []Widget{
			GroupBox{
				Title:  "Modpack archive",
				Layout: HBox{},
				Children: []Widget{
					LineEdit{
						AssignTo: &mw.zipPathEdit,
						Text:     "",
					},
					PushButton{
						Text:      "Обзор...",
						OnClicked: mw.selectZip,
					},
				},
			},
			GroupBox{
				Title:  "Папка назначения",
				Layout: HBox{},
				Children: []Widget{
					LineEdit{
						AssignTo: &mw.destDirEdit,
						Text:     "",
					},
					PushButton{
						Text:      "Обзор...",
						OnClicked: mw.selectDestDir,
					},
				},
			},
			GroupBox{
				Title:  "API ключ CurseForge",
				Layout: HBox{},
				Children: []Widget{
					LineEdit{
						AssignTo:     &mw.ApiKeyEdit,
						PasswordMode: true,
						Text:         "",
					},
				},
			},
			GroupBox{
				Title:  "Источник списка модов",
				Layout: VBox{},
				Children: []Widget{
					RadioButton{
						AssignTo: &mw.manifestRadio,
						Text:     "manifest.json",
						Checked:  true,
					},
					RadioButton{
						AssignTo: &mw.modlistRadio,
						Text:     "modlist.html",
					},
				},
			},
			PushButton{
				AssignTo:  &mw.startButton,
				Text:      "Начать загрузку",
				OnClicked: mw.startDownload,
			},
			ProgressBar{
				AssignTo: &mw.progressBar,
				MinValue: 0,
				MaxValue: 100,
			},
			TextEdit{
				AssignTo: &mw.logEdit,
				ReadOnly: true,
			},
		},
	}).Create(); err != nil {
		log.Fatalf("failed to create window: %w", err)
	}

	mw.Run()
}

func (mw *MyMainWindows) selectZip() {
	dlg := new(walk.FileDialog)
	dlg.Title = "Выберите ZIP-архив модпака"
	dlg.Filter = "ZIP архив (*.zip)|*.zip"
	if ok, err := dlg.ShowOpen(mw); err != nil {
		mw.log("Ошибка: " + err.Error())
		return
	} else if !ok {
		mw.zipPathEdit.SetText(dlg.FilePath)
	}
}

func (mw *MyMainWindows) selectDestDir() {
	dir, err := dialog.Directory().Title("Выберите папку назначения").Browse()
	if err != nil {
		if err.Error() == "Cancelled" {
			return
		}
		mw.log("Ошибка: " + err.Error())
		return
	}
	mw.destDirEdit.SetText(dir)
}
