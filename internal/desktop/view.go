package desktop

import (
	"log"

	"github.com/egoist/mygo"

	"tinyasr-desktop/internal/dictation"
)

// Here app shows the progress of dictation: this is dictation.View.

// Status colors the icon and tells in the panel what is wrong.
func (a *app) Status(state dictation.State, message string) {
	icon, template := iconPNG(state)
	mygo.RunOnMain(func() {
		if err := a.tray.SetIcon(icon, template); err != nil {
			log.Print(err)
		}
		a.panel.message.Set(message)
		a.shellState(state)
	})
}

func (a *app) Started(level func() float32, live bool) {
	play(a.soundStart)
	a.over.show(level, live)
}

func (a *app) Draft(text string) { a.over.text(text) }

func (a *app) Recognizing() {
	play(a.soundStop)
	a.over.busy()
}

func (a *app) Hide() { a.over.hide() }

func (a *app) Recognized(text string) {
	mygo.RunOnMain(func() { a.panel.last.Set(text) })
}

func (a *app) KeysCaptured(codes []uint16) {
	mygo.RunOnMain(func() { a.panel.keyCaptured(codes) })
}

func (a *app) fail(err error) {
	log.Print(err)
	a.Status(dictation.Warning, err.Error())
}
