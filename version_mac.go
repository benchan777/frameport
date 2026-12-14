//go:build darwin || mactest

package main

import "strings"

func init() {
	page = strings.NewReplacer(
		"@media(max-width:965px){header>.row", "@media(max-width:1020px){header>.row",
		"</style>", `@media(max-width:910px){header{padding-inline:2%;gap:8px}header>.row{gap:6px}header strong{font-size:18px}#settings svg{display:none}}</style>`,
	).Replace(page)
}
