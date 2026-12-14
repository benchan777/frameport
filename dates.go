package main

import (
	"sort"
	"strings"
	"time"
)

type dateGroup struct {
	Day   string
	Count int
}

// X-E5 gallery handles arrive newest first. Only use group offsets for
// a complete index. Unknown or partial dates fall back to observed photos.
func groupDates(b []byte) []dateGroup {
	if _, ok := dateTotal(b); !ok {
		return nil
	}
	n := int(u32(b))
	b = b[4:]
	groups := make([]dateGroup, 0, n)
	for i := 0; i < n; i++ {
		name, tail, _ := takeText(b[4:u32(b)])
		b = b[u32(b):]
		count := int(u32(tail))
		if count == 0 {
			continue
		}
		digits := strings.NewReplacer("-", "", "/", "", ":", "").Replace(name)
		if len(digits) < 8 {
			return nil
		}
		d, e := time.Parse("20060102", digits[:8])
		if e != nil {
			return nil
		}
		groups = append(groups, dateGroup{d.Format("2006-01-02"), count})
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].Day > groups[j].Day })
	return groups
}
func (c *camera) dateIndex() map[string]int {
	if len(c.groups) == 0 || int(c.dated) != len(c.ids) {
		return nil
	}
	result := map[string]int{}
	i := 0
	for _, g := range c.groups {
		if _, ok := result[g.Day]; !ok {
			result[g.Day] = i
		}
		i += g.Count
	}
	return result
}
