package desktop

import (
	"context"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"tinyasr-desktop/internal/i18n"
)

// Checks run on a schedule and from the menu: two installations at once are not allowed.
var (
	updateMu  sync.Mutex
	installed string // the version that is downloaded and waits for a restart
)

// checkUpdate installs a new version from GitHub releases if there is one, and
// returns the number of the one waiting for a restart, or an empty string.
func checkUpdate() (string, error) {
	updateMu.Lock()
	defer updateMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	up, err := mygo.Updater.Check(ctx)
	if err != nil || up == nil || up.Version == installed {
		return installed, err
	}
	if err := up.Install(ctx, nil); err != nil {
		return installed, err
	}
	installed = up.Version
	return installed, nil
}

// autoUpdate silently checks for updates at the start and every few hours.
// A new version works from the next start; ready is called when it is downloaded.
// While enabled is off, nothing goes online.
func autoUpdate(enabled *atomic.Bool, ready func(version string)) {
	for ; ; time.Sleep(6 * time.Hour) {
		if !enabled.Load() {
			continue
		}
		v, err := checkUpdate()
		if err != nil {
			log.Print("update: ", err)
		}
		if v != "" {
			ready(v)
		}
	}
}

// checkNow is the check from the icon menu: progress and answer show up in place of the version.
func (p *panel) checkNow() {
	if p.checking {
		return
	}
	p.checking = true
	p.note.Set(i18n.T("проверяю…", "checking…"))
	go func() {
		v, err := checkUpdate()
		mygo.RunOnMain(func() {
			p.checking = false
			p.update.Set(v)
			note := ""
			switch {
			case err != nil:
				log.Print("update: ", err)
				note = i18n.T("не удалось проверить", "check failed")
			case v == "":
				note = i18n.T("это последняя версия", "you are up to date")
			}
			p.note.Set(note)
			time.AfterFunc(3*time.Second, func() {
				mygo.RunOnMain(func() {
					if !p.checking {
						p.note.Set("")
					}
				})
			})
		})
	}()
}
