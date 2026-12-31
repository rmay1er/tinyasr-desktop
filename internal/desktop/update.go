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

// Проверка идёт по расписанию и из меню: две установки разом недопустимы.
var (
	updateMu  sync.Mutex
	installed string // версия, которая скачана и ждёт перезапуска
)

// checkUpdate ставит новую версию из релизов GitHub, если она есть, и
// возвращает номер той, что ждёт перезапуска, или пустую строку.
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

// autoUpdate тихо проверяет обновления при запуске и раз в несколько часов.
// Новая версия заработает со следующего запуска; ready вызывается, когда она
// скачана. Пока enabled выключен, в сеть не ходит.
func autoUpdate(enabled *atomic.Bool, ready func(version string)) {
	for ; ; time.Sleep(6 * time.Hour) {
		if !enabled.Load() {
			continue
		}
		v, err := checkUpdate()
		if err != nil {
			log.Print("обновление: ", err)
		}
		if v != "" {
			ready(v)
		}
	}
}

// checkNow — проверка из меню значка: ход и ответ видны на месте версии.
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
				log.Print("обновление: ", err)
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
