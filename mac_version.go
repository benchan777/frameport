//go:build darwin || mactest

package main

import (
	_ "embed"
	"strings"
)

//go:embed mac/preferences.js
var macSettingsJS string

func init() {
	page = strings.NewReplacer(
		"$('preferences').open&&!usageTimer", "($('preferences').open||window.macStorageVisible)&&!usageTimer",
		"</script></html>", "\n"+macSettingsJS+"\n</script></html>",
		"@media(max-width:965px){header>.row", "@media(max-width:1020px){header>.row",
		"</style>", `@media(max-width:910px){header{padding-inline:2%;gap:8px}header>.row{gap:6px}header strong{font-size:18px}#settings svg{display:none}}</style>`,
	).Replace(page)
}
