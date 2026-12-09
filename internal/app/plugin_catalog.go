package app

import (
	"github.com/nsgo-dev/nsgo/core"

	"github.com/HengWh/woodwind-music/internal/i18n"
	"github.com/HengWh/woodwind-music/internal/plugin"
)

func (a *app) installedPluginByID(id string) *plugin.Plugin {
	for _, p := range a.plugins {
		if p.Info().ID == id {
			return p
		}
	}
	return nil
}

func (a *app) subscribedCatalogGroups() []settingsGroupDef {
	var groups []settingsGroupDef
	for _, sub := range a.set.PluginFeeds {
		sub := sub
		if len(sub.Plugins) == 0 {
			continue
		}
		title := sub.Name
		if title == "" {
			title = sub.URL
		}
		group := settingsGroupDef{title: title}
		for _, entry := range sub.Plugins {
			entry := entry
			var lines []string
			meta := ""
			if entry.Repo != "" {
				meta = entry.Repo
			} else {
				meta = sub.Name
			}
			if entry.Version != "" {
				if meta != "" {
					meta += " · "
				}
				meta += entry.Version
			}
			if entry.DesktopOnly() {
				if meta != "" {
					meta += " · "
				}
				meta += i18n.T("Desktop only")
			} else if entry.IsPureJS() {
				if meta != "" {
					meta += " · "
				}
				meta += i18n.T("Pure JS")
			}
			if meta != "" {
				lines = append(lines, meta)
			}
			if entry.Description != "" {
				lines = append(lines, entry.Description)
			}
			if entry.Verification != "" {
				lines = append(lines, entry.Verification)
			}
			subText := ""
			for i, l := range lines {
				if i > 0 {
					subText += "\n"
				}
				subText += l
			}
			group.rows = append(group.rows, settingsRowDef{
				label: entry.Name,
				sub:   subText,
				control: func(p palette) core.Node {
					var buttons []core.Node
					if entry.Repo != "" {
						repoURL := "https://github.com/" + entry.Repo
						buttons = append(buttons, a.settingsAction(p, "GitHub", "plugin-feed-repo-"+entry.ID, false, func() {
							a.cx.OpenURL(repoURL, nil)
						}))
					} else if entry.Homepage != "" {
						hp := entry.Homepage
						buttons = append(buttons, a.settingsAction(p, i18n.T("Homepage"), "plugin-feed-home-"+entry.ID, false, func() {
							a.cx.OpenURL(hp, nil)
						}))
					}
					existing := a.installedPluginByID(entry.ID)
					androidUnsupported := entry.DesktopOnly() && a.cx.Env().OS() == core.OSAndroid
					switch {
					case existing != nil:
						ver := a.pluginAvailableUpdate(existing)
						if ver != "" {
							updating := a.installer.updating[entry.ID]
							lbl := i18n.Tf("Update to %s", ver)
							if updating {
								lbl = i18n.T("Updating…")
							}
							buttons = append(buttons, a.settingsAction(p, lbl, "plugin-feed-install-"+entry.ID, updating, func() {
								a.updatePlugin(existing)
							}))
						} else {
							buttons = append(buttons, a.settingsAction(p, i18n.T("Installed"), "plugin-feed-install-"+entry.ID, true, nil))
						}
					default:
						lbl := i18n.T("Install")
						if androidUnsupported {
							lbl = i18n.T("Desktop only")
						}
						buttons = append(buttons, a.settingsAction(p, lbl, "plugin-feed-install-"+entry.ID, a.installer.busy || androidUnsupported, func() {
							a.installer.github = false
							a.preparePlugin(func() (*plugin.Pending, error) {
								return fetchFeedEntry(sub.URL, entry, a.pluginDir())
							})
						}))
					}
					return core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: buttons}
				},
			})
		}
		groups = append(groups, group)
	}
	return groups
}
