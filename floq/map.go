package main

import (
	"sync"
)

//  used by "define map <name>

type map_s2s struct {
	name		string
	s2s		map[string]string
	mux		sync.RWMutex

	ref_count	uint8
}

//  get a string value of a <map>[string]string variable
//
//  if the value does not exist, the empty string is sent.
//  if the index is null then null string is sent

func (flo *flow) get_map_s2s(in_idx string_chan, sref *map_s2s) (
	out string_chan,
  ){

	out = make(string_chan)

	go func() {

		<- flo.compiling

		for {
			sv := &string_value{}

			iv := <- in_idx
			if iv.is_null == false {
				sref.mux.Lock()
				sv.string = sref.s2s[iv.string]
				sref.mux.Unlock()
			} else {
				sv.is_null = true
			}

			out <- sv

			flo = flo.next()
		}
	}()

	return out
}

//  does a value exist in a map[string]string?
//
//  implements the expression "exists <name>[idx]"

func (flo *flow) exists_map_s2s(in string_chan, sref *map_s2s) (
	out bool_chan,
  ){
	out = make(bool_chan)

	go func() {

		<- flo.compiling

		for {
			idx := <- in

			bv := &bool_value{}
			if idx.is_null == false {
				sref.mux.Lock()
				_, exists := sref.s2s[idx.string]
				sref.mux.Unlock()

				bv.bool = exists
			} else {
				bv.is_null = true
			}

			out <- bv

			flo = flo.next()
		}
	}()

	return out
}

//  unconditionally put a string value into a map[string]string
//  and send assigned value.
//
//  implements the statement "put <expr> to <name>[idx];".

func (flo *flow) put_map_s2s(
	val string_chan,
	idx string_chan,
	sref *map_s2s,
  ) {

	go func() {

		<- flo.compiling

		s2s := sref.s2s

		for {
			var vv, iv *string_value

			//  wait for "put <vv>"  and index "to s2s[<iv>]"

			for vv == nil || iv == nil {
				select {
				case i := <- idx:
					if iv != nil {
						flo.offbeat("iv")
					}
					iv = i
				case v := <-val:
					if vv != nil {
						flo.offbeat("vv")
					}
					vv = v
				}
			}

			//  if "put <vv>" exists and "to s2s[<iv>] exists
			//  then assign to s21s hash map.

			if vv.is_null == false && iv.is_null == false {
				sref.mux.Lock()
				s2s[iv.string] = vv.string
				sref.mux.Unlock()
			}

			flo = flo.next()
		}
	}()

	return
}

//  conditionally put a string value into a map[string]string
//  and send assigned value or null.
//
//  implements the statement "put <expr> to <name>[idx] when <expr>"

func (flo *flow) put_map_s2s_w(
	val string_chan,
	idx string_chan,
	when bool_chan,
	sref *map_s2s,
  ) {

	go func() {

		<- flo.compiling

		s2s := sref.s2s
		for {
			var vv *string_value
			var iv *string_value
			var wv *bool_value

			//  wait for "put <vv>"  and index "to s2s[<iv>]" and
			//  clause "when <wv>"

			for vv == nil || iv == nil || wv == nil {
				select {
				case v := <- val:
					if vv != nil {
						flo.offbeat("vv")
					}
					vv = v
				case i := <- idx:
					if iv != nil {
						flo.offbeat("iv")
					}
					iv = i
				case w := <- when:
					if wv != nil {
						flo.offbeat("wv")
					}
					wv = w
				}
			}

			//  if "when <wv>" is known to be true ...

			if wv.is_null == false && wv.bool == true {
				
				//  if "put <vv>" exists and "s2s[<iv>]" exists

				if vv.is_null == false && iv.is_null == false {
					sref.mux.Lock()
					s2s[iv.string] = vv.string
					sref.mux.Unlock()
				}
			}

			flo = flo.next()
		}
	}()
}

func (s2s *map_s2s) String() string {

	if s2s == nil {
		return "map_s2s(nil)"
	}
	return s2s.name
}
