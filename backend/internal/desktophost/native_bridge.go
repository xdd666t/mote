package desktophost

import (
	"github.com/egoist/mygo"

	"mote/backend/internal/core/foundation"
)

func init() {
	foundation.RegisterNativeDesktopBridge(&mygoDesktopBridge{})
}

type mygoDesktopBridge struct{}

func (b *mygoDesktopBridge) IsReady() bool {
	return mygo.App != nil && mygo.App.IsReady()
}

func activeWindow() *mygo.Window {
	if mygo.App == nil || !mygo.App.IsReady() {
		return nil
	}
	if w := mygo.FocusedWindow(); w != nil && !w.IsDestroyed() {
		return w
	}
	for _, w := range mygo.Windows() {
		if w != nil && !w.IsDestroyed() {
			return w
		}
	}
	return nil
}

func toFilters(filters []foundation.FileFilter) []mygo.FileFilter {
	if len(filters) == 0 {
		return nil
	}
	out := make([]mygo.FileFilter, 0, len(filters))
	for _, f := range filters {
		out = append(out, mygo.FileFilter{Name: f.Name, Extensions: f.Extensions})
	}
	return out
}

func (b *mygoDesktopBridge) PickDirectories(title, defaultDir string, multiple bool) ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:            activeWindow(),
		Title:             title,
		DefaultPath:       defaultDir,
		Directory:         true,
		Multiple:          multiple,
		CreateDirectories: true,
	})
}

func (b *mygoDesktopBridge) PickFiles(title, defaultDir string, multiple bool, filters []foundation.FileFilter) ([]string, error) {
	return mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      activeWindow(),
		Title:       title,
		DefaultPath: defaultDir,
		Directory:   false,
		Multiple:    multiple,
		Filters:     toFilters(filters),
	})
}

func (b *mygoDesktopBridge) SaveFileDialog(title, defaultPath string, filters []foundation.FileFilter) (string, error) {
	return mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:            activeWindow(),
		Title:             title,
		DefaultPath:       defaultPath,
		Filters:           toFilters(filters),
		CreateDirectories: true,
	})
}

func (b *mygoDesktopBridge) OpenPath(path string) error {
	return mygo.Shell.OpenPath(path)
}

func (b *mygoDesktopBridge) ShowItemInFolder(path string) {
	mygo.Shell.ShowItemInFolder(path)
}

func (b *mygoDesktopBridge) OpenExternal(rawURL string) error {
	return mygo.Shell.OpenExternal(rawURL)
}

func (b *mygoDesktopBridge) WriteClipboardText(text string) {
	mygo.Clipboard.WriteText(text)
}

func (b *mygoDesktopBridge) ReadClipboardText() string {
	return mygo.Clipboard.ReadText()
}

func (b *mygoDesktopBridge) OpenAtLogin() bool {
	return mygo.App.OpenAtLogin()
}

func (b *mygoDesktopBridge) InspectOpenAtLogin() foundation.StartupStatus {
	return inspectOpenAtLoginNative()
}

func (b *mygoDesktopBridge) SetOpenAtLogin(enabled bool) error {
	return mygo.App.SetOpenAtLogin(enabled)
}
