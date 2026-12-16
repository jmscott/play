/*
 *  Note:
 *	verify <kvcache>.store(<key>, <value>) only called once in flow.
 *	otherwise, we have a race.  ouch.
 *
 *	consider the mighty https://github.com/puzpuzpuz/xsync
 */

package main

import (
	"sync"
)

//  used by "define map <name>  TO  <string|uint64|bool>

type kv_cache struct {
	name		string

	cache		map[string]string
	mux		sync.RWMutex

	//  map a string to -> string, uint64, bool
	yy_type		int	//  yy_STRING ||  yy_UINT64  ||  yy_BOOL

	ref_count	int
}

var shared_kv		map[string]*kv_cache

func init() {

	shared_kv = make(map[string]*kv_cache)
}

func (kv_ref *kv_cache) String() string {
	if kv_ref == nil {
		return "(*kv_cache)(nil)"
	}
	return kv_ref.name
}

//  store a string value in a kvcache, send true if stored the first time,
//  or false if already stored.

func (flo *flow) kv_store(
	key string_chan,
	val string_chan,
	kv_ref *kv_cache,
) (out bool_chan) {

	out = make(bool_chan)

	go func() {

		<- flo.compiling

		for {
			var bv bool_value
			var kv, vv string_value

			kv_seen := false
			vv_seen := false

			for kv_seen == false || vv_seen == false {
				select {
				case kv = <- key:
					if kv_seen {
						flo.offbeat("kv")
					}
					kv_seen = true
				case vv = <- val:
					if vv_seen {
						flo.offbeat("vv")
					}
					vv_seen = true
				}
			}

			if kv.is_null == false && vv.is_null == false {
				kv_ref.mux.Lock()

				_, exists := kv_ref.cache[kv.string]
				if exists == false {
					kv_ref.cache[kv.string] = vv.string
				} else {
					bv.bool = true
				}

				kv_ref.mux.Unlock()
			} else {
				bv.is_null = true
			}

			out <- &bv

			flo = flo.next()
		}
	}()

	return out
}
