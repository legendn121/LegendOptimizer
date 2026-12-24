//go:build !windows

package main

// Outside Windows there is no tray: these do nothing, so the rest of the app
// can call them the same way everywhere.

type TrayItem struct {
	ID       int
	Text     string
	Checked  bool
	Disabled bool
	Sep      bool
}

type Tray struct {
	Menu    func() []TrayItem
	OnPick  func(id int)
	OnClick func()
}

func StartTray(class, tip string, t *Tray) *Tray { return nil }
func (t *Tray) SetTip(string)                    {}
func (t *Tray) Notify(string, string)            {}
func (t *Tray) Close()                           {}
func FocusOrOpen(string)                         {}
