package main

//
//  naive "jsets" are a replacement for JSON blobs, typically by configuation
//  files.  jsets seem more readable than JSON.  elements can be tagged,
//  although not required.  untagged elements can not be individually addressed
//  except in arrays by subscript.
//
//  elements are strings, uint64, bool, arrays and jsets.  the syntax is so
//  simple (like JSON) that it may be explcitly embedded in a yacc grammerm 
//
//  duplicate tagged entries generate an error.  ths behavior may change
//  to replace existing entry.  or, at set creation, an option to specify
//  behavior.  not sure which is best.
//
//  Note:
//	need to hide internal function via closues!!
//
//	arrays can only have string elements.  this will change.
//

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"hash"
	"hash/crc64"
	"slices"
	"sort"
	"strconv"
	"sync"
)

/*
 *  Elements of a jset may be named bool, uint63, string, jset and arrays of
 *  elements.  No two elements have the same name.  Two elements with different
 *  name but same value are distinct.
 *
 *	{
 *		a:"a",
 *		b:"a"
 *	}
 *
 *  the jset contains two elements.
 */
type jset struct {

	/*
	 *  Map values into their existence
	 */
	bare_bool		map[bool]bool
	bare_uint64		map[uint64]bool
	bare_string		map[string]bool
	bare_set		map[crc_64]bool
	bare_array		map[crc_64]bool

	/*
	 *  Map named elements onto their values
	 */
	name_bool		map[string]bool
	name_uint64		map[string]uint64
	name_string		map[string]string
	name_set		map[string]*jset
	name_array		map[string][]string

	mux			sync.RWMutex
}

//  crc of sets and arrays for equality op

type crc_64 uint64

//  two dimensional relation over string X string


func new_set() *jset {
	return &jset{
			bare_bool:	make(map[bool]bool),
			bare_uint64:	make(map[uint64]bool),
			bare_string:	make(map[string]bool),
			bare_set:	make(map[crc_64]bool),
			bare_array:	make(map[crc_64]bool),

			name_bool:	make(map[string]bool),
			name_uint64:	make(map[string]uint64),
			name_string:	make(map[string]string),
			name_set:	make(map[string]*jset),
			name_array:	make(map[string][]string),
	}
}

//  add a named uint64 element to a jset, erroring if element already exists

func (js *jset) add_name_uint64(name string, ele uint64) error {

	js.mux.Lock()
	defer js.mux.Unlock()

	if js.has_name(name) {
		return js.error("named element (%s) exists: %d", name, ele)
	}
	js.name_uint64[name] = ele

	return nil
}

//  add a uint64 element to a jset, erroring if element already exists

func (js *jset) add_bare_uint64(ele uint64) error {

	js.mux.Lock()
	defer js.mux.Unlock()

	_, exists := js.bare_uint64[ele]
	if exists {
		return js.error("uint64: element exists: %d", ele)
	}
	js.bare_uint64[ele] = true
	return nil
}

//  add a uint64 element to a jset, erroring if element already exists

func (js *jset) add_uint64(name string, ele uint64) error {

	js.mux.Lock()
	defer js.mux.Unlock()

	if name == "" {
		return js.add_bare_uint64(ele)
	}
	return js.add_name_uint64(name, ele)
}

//  add a named string element to a jset, erroring if element already exists

func (js *jset) add_name_string(name string, ele string) error {

	js.mux.Lock()
	defer js.mux.Unlock()

	if js.has_name(name) {
		return fmt.Errorf("string: named element exists: %js", name)
	}

	js.name_string[name] = ele
	return nil
}

func (js *jset) add_string(name, ele string) error {
	
	js.mux.Lock()
	defer js.mux.Unlock()

	if name == "" {
		return js.add_bare_string(ele)
	}
	return js.add_name_string(name, ele)
}

//  make an error associated with a particlar jset

func (js *jset) error(format string, args ...interface{}) error {

	return fmt.Errorf("jset: " + format, args...)  
}

//  add a string element to a jset, error if element already exists

func (js *jset) add_bare_string(ele string) error {

	js.mux.Lock()
	defer js.mux.Unlock()

	_, exists := js.bare_string[ele]
	if exists {
		return js.error("bare string element exists: %s", ele)
	}
	js.bare_string[ele] = true
	return nil
}

//  add a named jset element to a jset, error if element already exists

func (js *jset) add_name_set(name string, ele *jset) error {

	if js == ele {
		return fmt.Errorf("jset: parent set same ass element")
	}

	//  ok if "ele" changes during call, so no need for lock

	js.mux.Lock()
	defer js.mux.Unlock()

	if js.has_name(name) {
		return fmt.Errorf("jset: named element exists: %s", name)
	}

	js.name_set[name] = ele
	return nil
}

//  add a named bool element to a jset, error if bool already exists

func (js *jset) add_name_bool(name string, ele bool) error {

	js.mux.Lock()
	defer js.mux.Unlock()

	if js.has_name(name) {
		return fmt.Errorf("bool: named element exists: %s", name)
	}

	js.name_bool[name] = ele
	return nil
}

//  add a bool element to a jset, error if bool already exists

func (js *jset) add_bare_bool(ele bool) error {

	js.mux.Lock()
	defer js.mux.Unlock()

	_, exists := js.bare_bool[ele]
	if exists {
		return js.error("named element exists: %t", ele)
	}
	js.bare_bool[ele] = true
	return nil
}

//  add a named bool element to a jset, error if bool already exists

func (js *jset) add_bool(name string, ele bool) error {

	js.mux.Lock()
	defer js.mux.Unlock()

	if name == "" {
		return js.add_bare_bool(ele)
	}
	return js.add_name_bool(name, ele)
}

//  added a named array []string element to a jset, error if array already
//  exists
//
//  Note:
//	the ele []string must be static, sincle the under lieing point
//	to backing store may move.

func (js *jset) add_name_array(name string, ele []string) error {
	js.mux.Lock()
	defer js.mux.Unlock()

	if js.has_name(name) {
		return fmt.Errorf("array: named element exists: %s", name)
	}
	js.name_array[name] = ele
	return nil
}

//  add an array []string element to a jset, error if array already exists
//
//  Note:
//	the ele []string must be static, sincle the under lieing point
//	to backing store may move.

func (js *jset) add_bare_array(ele []string) error {
	js.mux.Lock()
	defer js.mux.Unlock()

	crc := js.crc64_array(ele)
	_, exists := js.bare_array[crc]
	if exists {
		return js.error("array element exists: %s", ele)
	}
	js.bare_array[crc] = true
	return nil
}

//  add array, bare if name=="" or named otherwise
//
//  Note:
//	the ele []string must be static, sincle the under lieing point
//	to backing store may move.

func (js *jset) add_array(name string, ele []string) error {

	js.mux.Lock()
	defer js.mux.Unlock()

	if name == "" {
		return js.add_bare_array(ele)
	}
	return js.add_name_array(name, ele)
}

//  crc64 checksum of an array []string used inequality

func (js *jset) crc64_array(strings []string) crc_64 {

	sha := sha256.New()

        buf := make([]byte, 8)
	for i, str := range strings {
		binary.BigEndian.PutUint64(buf[:], uint64(i))
		sha.Write(buf)
		sha.Write([]byte(str))
	}
	return crc_64(
		crc64.Checksum(
			sha.Sum(nil),
			crc64.MakeTable(crc64.ECMA),
		),
	)
}

//  count of elements in jset.  no recursive descent.

func (js *jset) count() uint64 {

	js.mux.RLock()
	defer js.mux.RUnlock()

	return uint64(
		len(js.bare_bool) +
		len(js.bare_uint64) +
		len(js.bare_string) +
		len(js.bare_set) +
		len(js.bare_array) +

		len(js.name_bool) +
		len(js.name_uint64) +
		len(js.name_string) +
		len(js.name_set) +
		len(js.name_array))
}

//  is jset js1 equal to jset js2

func (js1 *jset) equals(js2 *jset) bool {

	js1.mux.RLock()
	js2.mux.RLock()
	defer func () {
		js2.mux.RUnlock()
		js1.mux.RUnlock()
	}()

	return js1.crc64() == js2.crc64()
}

//  sha256 of bare and named bools
//  assume jset already read locked.
//
//  should not expose sum_bool()

func (js *jset) sum_bool(h hash.Hash) {

	//  write the bare bools, false, then true

	if js.bare_bool[false] == true {
		h.Write([]byte{0x0})
	}
	if js.bare_bool[true] == true {
		h.Write([]byte{0x1})
	}

	//  write the named bools in lexical order of name

	type nv struct {
		Name   string
		Value bool
	}

	var ss []nv
	for n, v := range js.name_bool {
		ss = append(ss, nv{n, v})
	}
	sort.Slice(ss, func(i, j int) bool {
		return ss[i].Name < ss[j].Name
	})

	for i := 0;  i < len(ss);  i++ {
		var buf [8]byte

		binary.BigEndian.PutUint64(buf[:], uint64(i))
		h.Write(buf[:8])

		h.Write([]byte(ss[i].Name))
		if ss[i].Value == true {
			h.Write([]byte{0x1})
		} else {
			h.Write([]byte{0x0})
		}
	}
}

//  sha256 of bare and named uint64
//  assume we are already read locked.

func (js *jset) sum_uint64(h hash.Hash) {

	//  add untagged uint64 to sha256
	//  build array, sort, then hashsum 8 bytes per uint64
	//  in array order

	ui64 := make([]uint64, len(js.bare_uint64))
	i := 0
	for k, _ := range js.bare_uint64 {
		ui64[i] = k
		i++
	}
	slices.Sort(ui64)
	buf := make([]byte, 8)
	for i, v := range ui64 {
		binary.BigEndian.PutUint64(buf[:], uint64(i))
		h.Write(buf[:8])

		binary.BigEndian.PutUint64(buf[:], uint64(v))
		h.Write(buf[:8])
	}

	//  write the named uint64 in lexical order of name

	type nv struct {
		Name	string
		Value	uint64
	}

	var ss []nv
	for n, v := range js.name_uint64 {
		ss = append(ss, nv{n, v})
	}
	sort.Slice(ss, func(i, j int) bool {
		return ss[i].Name < ss[j].Name
	})

	for i := 0;  i < len(ss);  i++ {
		var buf [8]byte

		binary.BigEndian.PutUint64(buf[:], uint64(i))
		h.Write(buf[:8])
		
		h.Write([]byte(ss[i].Name))

		binary.BigEndian.PutUint64(buf[:], uint64(ss[i].Value))
		h.Write(buf[:8])
	}
}

//  sha256 of bare and named strings
//  assume we are already read locked.

func (js *jset) sum_string(h hash.Hash) {

	//  hash the bare strings.
	//  build array of strings, sort, then hashsum bytes of each string in
	//  array order.

	strs := make([]string, len(js.bare_string))
	i := 0
	for k, _ := range js.bare_string {
		strs[i] = k
		i++
	}
	sort.Strings(strs)
	for i, v := range strs {
		var buf [8]byte

		binary.BigEndian.PutUint64(buf[:], uint64(i))
		h.Write(buf[:8])

		h.Write([]byte(v))
	}

	//  write the named strings in lexical order of name

	type nv struct {
		Name	string
		Value	string
	}

	var ss []nv
	for n, v := range js.name_string {
		ss = append(ss, nv{n, v})
	}
	sort.Slice(ss, func(i, j int) bool {
		return ss[i].Name < ss[j].Name
	})

	for i := 0;  i < len(ss);  i++ {
		var buf [8]byte

		binary.BigEndian.PutUint64(buf[:], uint64(i))
		h.Write(buf[:8])
		
		h.Write([]byte(ss[i].Name))
		h.Write([]byte(ss[i].Value))
	}
}

//  sha256 sum of bare and named sets using crc64 signature
//  assume we are already read locked.

func (js *jset) sum_set(h hash.Hash) {

	//  hash crc64s of bare_set elements

	crc := make([]crc_64, len(js.bare_set))
	i := 0
	for c64, _  := range js.bare_set {
		crc[i] = c64
		i++
	}

	//  sum crcs of elements in sorted order

	slices.Sort(crc)
	for i, v := range crc {
		var buf [8]byte

		binary.BigEndian.PutUint64(buf[:], uint64(i))
		h.Write(buf[:])

		binary.BigEndian.PutUint64(buf[:], uint64(v))
		h.Write(buf[:])
	}

	//  sum crc64 of named sets

	type nv struct {
		Name	string
		Value	crc_64
	}

	var ss []nv
	for n, v := range js.name_set {
		ss = append(ss, nv{n, v.crc64()})
	}
	sort.Slice(ss, func(i, j int) bool {
		return ss[i].Name < ss[j].Name
	})

	for i := 0;  i < len(ss);  i++ {
		var buf [8]byte

		binary.BigEndian.PutUint64(buf[:], uint64(i))
		h.Write(buf[:])
		
		h.Write([]byte(ss[i].Name))
		binary.BigEndian.PutUint64(buf[:], uint64(ss[i].Value))
		h.Write(buf[:])
	}
}

//  calculate sha256 of jset
//  assume we are already read locked.

func (js *jset) sha256() []byte {

	h := sha256.New()

	//  sum bare and named elements of sets
	js.sum_bool(h)
	js.sum_uint64(h)
	js.sum_string(h)
	js.sum_set(h)

	return h.Sum(nil)
}

//  format crc64 as string with trailing ellipse if truncated
//  assume we are already read locked.

func (js *jset) crc64_brief(clen int, ellipse bool) string {

	return string_brief(
		strconv.FormatUint(uint64(js.crc64()), 10), clen, ellipse)
}

//  make a crc64 of jset by sum of sha256 sums of elements:
//  crc64(sha256(elements))
//  assume we are already read locked.

func (js *jset) crc64() crc_64 {

	tab := crc64.MakeTable(crc64.ECMA)
	h := crc64.New(tab)

	h.Write(js.sha256())

	return crc_64(h.Sum64())
}

//  Note: too complex.  ought to just be name{element_count}!
//
//  Need to insure not called from writer in error message!!

func (js *jset) String() string {
	
	js.mux.RLock()
	defer js.mux.RLock()

	var str string

	str = strconv.FormatUint(uint64(js.crc64()), 10)

	l := len(js.name_bool)
	if l > 0 {
		str += " b=" + strconv.Itoa(l)
	}

	l = len(js.name_uint64)
	if l > 0 {
		str += " ui=" + strconv.Itoa(l)
	}

	l = len(js.name_string)
	if l > 0 {
		str += " str=" + strconv.Itoa(l)
	}

	l = len(js.name_set)
	if l > 0 {
		str += " jset=" + strconv.Itoa(l)
	}

	l = len(js.name_array)
	if l > 0 {
		str += " arr=" + strconv.Itoa(l)
	}

	return str
}

//  does the jset contain this named element?
//  assume we are already write locked.

func (js *jset) has_name(name string) bool {
	
	if _, ok := js.name_bool[name];  ok == true {
		return true
	}
	if _, ok := js.name_uint64[name];  ok == true {
		return true
	}
	if _, ok := js.name_string[name];  ok == true {
		return true
	}
	if _, ok := js.name_set[name];  ok == true {
		return true
	}
	if _, ok := js.name_array[name];  ok == true {
		return true
	}
	return false
}
