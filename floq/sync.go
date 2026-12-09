//  Note: consider the mighty https://github.com/puzpuzpuz/xsync

package main

import (
	"sync"
)

//  used by "define map <name>  TO  <string|uint64|bool>

type sync_map struct {
	name		string
	smap		sync.Map

	//  map a string to -> string, uint64, bool
	yy_type		int	//  yy_STRING ||  yy_UINT64  ||  yy_BOOL
}

func (smap *sync_map) String() string {
	if smap == nil {
		return "(*sync_map)(nil)"
	}
	return smap.name
}

func (flo *flow) smap_los_loaded(
	idx string_chan,
	val string_chan,
	smap_ref *sync_map,
) (out bool_chan) {

	out = make(bool_chan)

	go func() {

		<- flo.compiling

		for {
			var bv bool_value
			var iv, vv *string_value

			for iv == nil || vv == nil {
				select {
				case i := <- idx:
					if iv != nil {
						flo.offbeat("iv")
					}
					iv = i
				case v := <- val:
					if vv != nil {
						flo.offbeat("vv")
					}
					vv = v
				}
			}

			if iv.is_null == false && vv.is_null == false {
				_, bv.bool = smap_ref.smap.LoadOrStore(
						iv.string,
						vv.string,
				)
			} else {
				bv.is_null = true
			}

			out <- &bv

			flo = flo.next()
		}
	}()

	return out
}
