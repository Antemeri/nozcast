package web

import "github.com/Antemeri/nozcast/internal/i18n"

// place is an entry of the menu. Section is what the pages of this place announce as theirs.
type place struct {
	Section, Path, Icon, Label string
	Bar                        bool // also in the bar of a phone, which has little room
}

// menu returns the places of the site, in groups. The administrator has a few more.
func menu(tr *i18n.Translator, admin bool) [][]place {
	find := []place{
		{Section: "home", Path: "/", Icon: "home", Label: tr.T("nav.home"), Bar: true},
		{Section: "inbox", Path: "/boite", Icon: "inbox", Label: tr.T("inbox.title")},
		{Section: "search", Path: "/chercher", Icon: "search", Label: tr.T("nav.search"), Bar: true},
	}
	listen := []place{
		{Section: "library", Path: "/bibliotheque", Icon: "library", Label: tr.T("nav.library"), Bar: true},
		{Section: "queue", Path: "/file", Icon: "queue", Label: tr.T("nav.queue"), Bar: true},
		{Section: "playlists", Path: "/playlists", Icon: "playlist", Label: tr.T("playlists.title")},
		{Section: "folders", Path: "/dossiers", Icon: "folder", Label: tr.T("folders.title")},
		{Section: "bookmarks", Path: "/signets", Icon: "bookmark", Label: tr.T("bookmarks.title")},
		{Section: "history", Path: "/historique", Icon: "history", Label: tr.T("history.title")},
		{Section: "stats", Path: "/statistiques", Icon: "stats", Label: tr.T("stats.title")},
	}
	var manage []place
	if admin {
		find = append(find, place{Section: "explore", Path: "/explorer", Icon: "compass", Label: tr.T("nav.explore")})
		manage = append(manage, place{Section: "downloads", Path: "/telechargements", Icon: "download", Label: tr.T("nav.downloads")})
	}
	manage = append(manage, place{Section: "settings", Path: "/reglages", Icon: "settings", Label: tr.T("nav.settings")})
	return [][]place{find, listen, manage}
}
