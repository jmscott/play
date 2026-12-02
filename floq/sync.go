package main

import (
	"sync"
)

//  used by "define map <name>

type sync_map struct {
	name		string
	smap		sync.Map
}
