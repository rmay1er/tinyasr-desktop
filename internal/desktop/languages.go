package desktop

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"tinyasr-desktop/internal/i18n"
	"tinyasr-desktop/internal/models"
)

type languageManager struct {
	open                                         *ui.Signal[bool]
	query, downloading, failed, confirm, message *ui.Signal[string]
	percent, revision                            *ui.Signal[int]
	cancel                                       context.CancelFunc
}

func newLanguageManager() languageManager {
	return languageManager{
		open:        ui.NewSignal(false),
		query:       ui.NewSignal(""),
		downloading: ui.NewSignal(""),
		failed:      ui.NewSignal(""),
		confirm:     ui.NewSignal(""),
		message:     ui.NewSignal(""),
		percent:     ui.NewSignal(0),
		revision:    ui.NewSignal(0),
	}
}

func (a *app) installLanguage(code string) {
	m := &a.panel.languages
	if m.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.failed.Set("")
	m.confirm.Set("")
	m.message.Set("")
	m.percent.Set(0)
	m.downloading.Set(code)
	go func() {
		defer cancel()
		err := models.Install(ctx, a.dir, code, func(n int) {
			mygo.RunOnMain(func() { m.percent.Set(n) })
		})
		mygo.RunOnMain(func() {
			m.cancel = nil
			m.downloading.Set("")
			switch {
			case err == nil:
				m.revision.Set(m.revision.Peek() + 1)
				m.message.Set(langNames[code] + i18n.T(" • Установлен", " • Installed"))
			case errors.Is(err, context.Canceled):
				m.message.Set(i18n.T("Загрузка отменена", "Download cancelled"))
			default:
				log.Printf("install %s: %v", code, err)
				m.failed.Set(code)
				m.message.Set(i18n.T("Ошибка загрузки", "Download failed"))
				if errors.Is(err, models.ErrIntegrity) {
					m.message.Set(i18n.T("Ошибка проверки", "Integrity check failed"))
				}
			}
		})
	}()
}

func packCodes(code string) string {
	var codes []string
	for _, c := range langCodes {
		if models.SamePack(c, code) {
			codes = append(codes, c)
		}
	}
	return strings.Join(codes, ", ")
}

func (m *languageManager) close() {
	m.confirm.Set("")
	m.open.Set(false)
}

func (a *app) languageView() {
	p := a.panel
	m := &p.languages
	ui.Row().Style(row).Children(func() {
		ui.Text(i18n.T("Языки речи", "Speech languages")).Style(heading, grow)
		ui.Button(i18n.T("Готово", "Done")).OnClick(m.close)
	})
	ui.TextInput(m.query).Placeholder(i18n.T("Название или код", "Search by name or code"))
	ui.Show(func() bool { return m.downloading.Get() != "" }, func() {
		ui.Row().Style(row).Children(func() {
			ui.Text(func() string { return fmt.Sprintf("%s · %d%%", m.downloading.Get(), m.percent.Get()) }).Style(label)
			ui.Button(i18n.T("Отмена", "Cancel")).OnClick(func() {
				if m.cancel != nil {
					m.cancel()
				}
			})
		})
		ui.ProgressBar(func() float64 { return float64(m.percent.Get()) / 100 })
	})
	ui.Show(func() bool { return m.message.Get() != "" }, func() {
		ui.Row().Style(row).Children(func() {
			ui.Text(m.message).Style(label)
			ui.Show(func() bool { return m.failed.Get() != "" }, func() {
				ui.Button(i18n.T("Повторить", "Retry")).OnClick(func() { a.installLanguage(m.failed.Peek()) })
			})
		})
	})
	ui.Show(func() bool { return m.confirm.Get() != "" }, func() {
		ui.Column().Style(card, s.Gap(4)).Children(func() {
			ui.Text(func() string {
				return i18n.T("Удалить пакет? ", "Remove pack? ") + packCodes(m.confirm.Get())
			}).Style(s.FontSize(12))
			ui.Row().Style(row).Children(func() {
				ui.Button(i18n.T("Отмена", "Cancel")).OnClick(func() { m.confirm.Set("") })
				ui.Button(i18n.T("Удалить пакет", "Remove pack")).OnClick(func() {
					code := m.confirm.Peek()
					m.confirm.Set("")
					m.failed.Set("")
					if err := models.Remove(a.dir, code, p.lang.Peek()); err != nil {
						m.message.Set(i18n.T("Не удалось удалить пакет", "Could not remove pack"))
						return
					}
					m.message.Set(i18n.T("Пакет удалён", "Pack removed"))
					m.revision.Set(m.revision.Peek() + 1)
				})
			})
		})
	})
	ui.ScrollView().Style(s.Grow(1), s.Basis(0), s.MinHeight(0)).Children(func() {
		ui.Column().Style(card).Children(func() {
			ui.For(func() []string {
				m.revision.Get()
				q := strings.ToLower(strings.TrimSpace(m.query.Get()))
				var installed, available []string
				for _, code := range langCodes {
					if !strings.Contains(strings.ToLower(langNames[code]+" "+code), q) {
						continue
					}
					if models.Installed(a.dir, code) {
						installed = append(installed, code)
					} else {
						available = append(available, code)
					}
				}
				return append(installed, available...)
			}, func(code string) string { return code }, a.languageRow)
		})
	})
}

// languageRow is one row per language: a click on the name selects an installed one.
func (a *app) languageRow(code string) {
	p := a.panel
	m := &p.languages
	installed := func() bool {
		m.revision.Get()
		return models.Installed(a.dir, code)
	}
	title := func() {
		ui.Text(langNames[code]).Style(s.FontSize(13))
		ui.Text(code).Style(langMeta)
	}
	ui.Row().Style(langRow).Children(func() {
		ui.Show(installed, func() {
			use := i18n.T("Выбрать", "Use")
			ui.ButtonBase().Label(use+" "+langNames[code]).Style(langTitle, hoverRow).OnClick(func() {
				p.lang.Set(code)
				m.close()
			}).Children(title)
			ui.Show(func() bool { return p.lang.Get() == code }, func() {
				ui.Text("✓").Style(s.FontSize(13), s.TextColor(s.Palette.Accent), s.Padding(3))
			}, func() {
				ui.Show(func() bool { return !models.Bundled(code) && !models.SamePack(code, p.lang.Get()) }, func() {
					ui.ButtonBase().Style(updateLink).OnClick(func() { m.confirm.Set(code) }).Children(func() {
						ui.Text(i18n.T("Удалить", "Remove"))
					})
				})
			})
		}, func() {
			ui.Row().Style(langTitle).Children(title)
			ui.Show(func() bool { return m.downloading.Get() == "" }, func() {
				ui.ButtonBase().Style(updateLink).Tooltip(packCodes(code)).OnClick(func() { a.installLanguage(code) }).Children(func() {
					ui.Text(fmt.Sprintf(i18n.T("Скачать %.0f МБ", "Install %.0f MB"), float64(models.DownloadSize(code))/1e6))
				})
			})
		})
	})
}

var (
	langRow   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Height(24))
	langTitle = s.Of(s.Direction(s.Horizontal), s.Grow(1), s.Justify(s.Start), s.Align(s.Center), s.Gap(6), s.Padding(3), s.Radius(6))
	langMeta  = s.Of(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
	hoverRow  = s.Of(s.Hover(s.Background(s.RGBA(127, 127, 127, 0.2))))
)
