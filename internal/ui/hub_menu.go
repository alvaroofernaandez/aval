package ui

import "github.com/alvaroofernaandez/aval/internal/i18n"

// The hub's menu: its entries, their groups, icons and letters (DESIGN.md
// section 10, Menu and Hub icons).

// hubEntry is one menu row. group is set on the first entry of a group only.
// icon and ascii are its glyph in each tier (one cell, non-ambiguous width),
// key the letter that opens it, and keys what its view offers, for the pane.
type hubEntry struct {
	group, name, view, desc string
	icon, ascii, key        string
	keys                    [][2]string
}

// hubMenu is ten entries in four groups of at most three (Hick).
var hubMenu = []hubEntry{
	{group: i18n.Key("hub.group.setup"), name: i18n.Key("hub.install.name"), view: viewInstall, icon: "⇣", ascii: "v", key: "i",
		desc: i18n.Key("hub.install.desc"), keys: [][2]string{{"enter", i18n.Key("hub.install.enter")}}},
	{name: i18n.Key("hub.update.name"), view: viewUpdate, icon: "⟳", ascii: "@", key: "u",
		desc: i18n.Key("hub.update.desc"), keys: [][2]string{{"enter", i18n.Key("hub.update.enter")}}},
	{name: i18n.Key("hub.sync.name"), view: viewSync, icon: "⇄", ascii: "=", key: "s",
		desc: i18n.Key("hub.sync.desc"), keys: [][2]string{{"enter", i18n.Key("hub.sync.enter")}}},
	{group: i18n.Key("hub.group.health"), name: i18n.Key("hub.doctor.name"), view: viewDoctor, icon: "⊞", ascii: "+", key: "d",
		desc: i18n.Key("hub.doctor.desc"), keys: [][2]string{{"enter", i18n.Key("hub.doctor.enter")}, {"f", i18n.Key("hub.doctor.fix")}}},
	{name: i18n.Key("hub.secrets.name"), view: viewSecrets, icon: "⊡", ascii: "$", key: "e",
		desc: i18n.Key("hub.secrets.desc"), keys: [][2]string{{"enter", i18n.Key("hub.secrets.enter")}}},
	{group: i18n.Key("hub.group.undo"), name: i18n.Key("hub.backups.name"), view: viewBackups, icon: "◷", ascii: "o", key: "b",
		desc: i18n.Key("hub.backups.desc"), keys: [][2]string{{"enter", i18n.Key("hub.backups.enter")}, {"p", i18n.Key("hub.backups.pin")}}},
	{name: i18n.Key("hub.uninstall.name"), view: viewUninstall, icon: "⌫", ascii: "x", key: "x",
		desc: i18n.Key("hub.uninstall.desc"), keys: [][2]string{{"enter", i18n.Key("hub.uninstall.enter")}}},
	{group: i18n.Key("hub.group.tools"), name: i18n.Key("hub.settings.name"), view: viewSettings, icon: "⎈", ascii: "*", key: ",",
		desc: i18n.Key("hub.settings.desc"), keys: [][2]string{{"enter", i18n.Key("hub.settings.enter")}}},
	{name: i18n.Key("hub.dev.name"), view: viewDev, icon: "⧉", ascii: "#", key: "v",
		desc: i18n.Key("hub.dev.desc"), keys: [][2]string{{"enter", i18n.Key("hub.dev.enter")}, {"n", i18n.Key("hub.dev.new")}}},
	{name: i18n.Key("hub.about.name"), view: viewAbout, icon: "◉", ascii: "i", key: "a",
		desc: i18n.Key("hub.about.desc"), keys: [][2]string{{"enter", i18n.Key("hub.about.enter")}}},
}

// liveWithoutRepo are the entries that work before anything is set up.
var liveWithoutRepo = map[string]bool{viewInstall: true, viewBackups: true, viewSettings: true, viewAbout: true, viewSecrets: true}

func hubEntryFor(name string) hubEntry {
	for _, e := range hubMenu {
		if e.view == name {
			return e
		}
	}
	return hubEntry{}
}
