package main

// Note: change uint64 to uint63!  for compatiblebilit with signed uint63!

import (
	"strconv"
)

//  uint64 value passed between flow operators

type uint64_value struct {
	uint64

	is_null		bool
}

//
//  i am a river to my uint64s
//
//  Note:
//	think deeply about sending uint64_value{} instead of &uint64_value
//	how to benchmark?
//

type uint64_chan chan uint64_value

//  table of boolean, relational operations on uint64

type relop_uint64_func func (*flow, uint64_chan, uint64_chan) bool_chan
var relop_uint64 = map[int]relop_uint64_func{
		GT:			gt_ui64,
		GTE:			gte_ui64,
		EQ:			eq_ui64,
		NEQ:			neq_ui64,
		LTE:			lte_ui64,
		LT:			lt_ui64,
	}

//  Wait for both left and right hand uint64_value of any binary operator

func (left uint64_chan) wait2(right uint64_chan) (lv, rv uint64_value) {

	l_seen := false
	r_seen := false

	for l_seen == false || r_seen == false {
		select {

		case lv = <- left:
			if l_seen {
				freak("lv seen twice")
			}
			l_seen = true
		case rv = <- right:
			if r_seen {
				freak("rv seen twice")
			}
			r_seen = true
		}
	}
	return
}

//  op: left_ui64 % right_ui64

func (flo *flow) mod_ui64(left, right uint64_chan) (out uint64_chan) {

	out = make(uint64_chan)

	go func() {

		<-flo.compiling

		for {
			lv, rv := left.wait2(right)

			out <- uint64_value{
				uint64:	lv.uint64 % rv.uint64,
				is_null: lv.is_null || rv.is_null,
			}

			flo = flo.next()
		}
	}()

	return out
}

//  op: left_ui64 == right_ui64

func (flo *flow) eq_ui64(left, right uint64_chan) (out bool_chan) {

	out = make(bool_chan)

	go func() {
		<-flo.compiling

		for {
			lv, rv := left.wait2(right)

			out <- &bool_value{
				bool:	lv.uint64 == rv.uint64,
				is_null: lv.is_null || rv.is_null,
			}

			flo = flo.next()
		}
	}()

	return out
}

//  unbound version of flo.eq_ui64(), in operator table

func eq_ui64(flo *flow, left, right uint64_chan) (out bool_chan) {
	return flo.eq_ui64(left, right)
}

//  op: left_ui64 != right_ui64

func (flo *flow) neq_ui64(left, right uint64_chan) (out bool_chan) {

	out = make(bool_chan)

	go func() {
		<-flo.compiling

		for {
			lv, rv := left.wait2(right)

			out <- &bool_value{
				bool:	lv.uint64 != rv.uint64,
				is_null:lv.is_null || rv.is_null,
			}

			flo = flo.next()
		}
	}()

	return out
}

//  unbound version of flo.neq_ui64(), in operator table

func neq_ui64(flo *flow, left, right uint64_chan) (out bool_chan) {
	return flo.neq_ui64(left, right)
}

//  op: left_ui64 > right_ui64

func (flo *flow) gt_ui64(left, right uint64_chan) (out bool_chan) {

	out = make(bool_chan)

	go func() {

		<-flo.compiling

		for {
			lv, rv := left.wait2(right)

			out <- &bool_value{
				bool:	lv.uint64 > rv.uint64,
				is_null:lv.is_null || rv.is_null,
			}

			flo = flo.next()
		}
	}()

	return out
}

//  unbound version of flo.gt_ui64(), in operator table

func gt_ui64(flo *flow, left, right uint64_chan) (out bool_chan) {
	return flo.gt_ui64(left, right)
}

//  op: left_ui64 >= right_ui64

func (flo *flow) gte_ui64(left, right uint64_chan) (out bool_chan) {

	out = make(bool_chan)

	go func() {

		<-flo.compiling

		for {
			lv, rv := left.wait2(right)

			out <- &bool_value{
				bool: lv.uint64 >= rv.uint64,
				is_null: lv.is_null || rv.is_null,
			}

			flo = flo.next()
		}
	}()

	return out
}

//  unbound version of flo.gte_ui64(), in operator table

func gte_ui64(flo *flow, left, right uint64_chan) (out bool_chan) {
	return flo.gte_ui64(left, right)
}

//  op: left_ui64 < right_ui64

func (flo *flow) lt_ui64(left, right uint64_chan) (out bool_chan) {

	out = make(bool_chan)

	go func() {

		<-flo.compiling

		for {
			lv, rv := left.wait2(right)

			out <- &bool_value{
				bool:	lv.uint64 < rv.uint64,
				is_null:lv.is_null || rv.is_null,
			}

			flo = flo.next()
		}
	}()

	return out
}

//  unbound version of flo.lt_ui64(), in operator table

func lt_ui64(flo *flow, left, right uint64_chan) (out bool_chan) {
	return flo.lt_ui64(left, right)
}

//  op: left_ui64 <= right_ui64

func (flo *flow) lte_ui64(left, right uint64_chan) (out bool_chan) {

	out = make(bool_chan)

	go func() {

		<-flo.compiling

		for {
			lv, rv := left.wait2(right)

			out <- &bool_value{
				bool:	lv.uint64 <= rv.uint64,
				is_null: lv.is_null || rv.is_null,
			}

			flo = flo.next()
		}
	}()

	return out
}

//  unbound version of flo.lte_ui64(), in operator table

func lte_ui64(flo *flow, left, right uint64_chan) (out bool_chan) {
	return flo.lte_ui64(left, right)
}

//  op: left_ui64 + right_ui64
//
//  Note: no overflow!

func (flo *flow) add_ui64(left, right uint64_chan) (out uint64_chan) {

	out = make(uint64_chan)

	go func() {

		<-flo.compiling

		for {
			lv, rv := left.wait2(right)

			out <- uint64_value{
				uint64:	lv.uint64 + rv.uint64,
				is_null:	lv.is_null || rv.is_null,
			}

			flo = flo.next()
		}
	}()

	return out
}

//  op: left_ui64 * right_ui64

func (flo *flow) mul_ui64(left, right uint64_chan) (out uint64_chan) {

	out = make(uint64_chan)

	go func() {

		<-flo.compiling

		for {
			lv, rv := left.wait2(right)

			out <- uint64_value{
				uint64:	lv.uint64 * rv.uint64,
				is_null:	lv.is_null || rv.is_null,
			}

			flo = flo.next()
		}
	}()

	return out
}

//  op: left_ui64 - right_ui64

func (flo *flow) sub_ui64(left, right uint64_chan) (out uint64_chan) {

	out = make(uint64_chan)

	go func() {

		<-flo.compiling

		for {
			lv, rv := left.wait2(right)

			out <- uint64_value{
				uint64:	lv.uint64 - rv.uint64,
				is_null:	lv.is_null || rv.is_null,
			}

			flo = flo.next()
		}
	}()

	return out
}

//  op: left_ui64 / right_ui64

func (flo *flow) div_ui64(left, right uint64_chan) (out uint64_chan) {

	out = make(uint64_chan)

	go func() {

		<-flo.compiling

		for {
			lv, rv := left.wait2(right)

			out <- uint64_value{
				uint64:	lv.uint64 / rv.uint64,
				is_null:	lv.is_null || rv.is_null,
			}

			flo = flo.next()
		}
	}()

	return out
}

//  op: send constant ui64

func (flo *flow) const_ui64(u64 uint64) (out uint64_chan) {

	out = make(uint64_chan)
	go func() {
		<-flo.compiling

		for {
			out <- uint64_value{
				uint64:	u64,
				is_null: false,
			}

			flo = flo.next()
		}
	}()

	return out
}

//  op: cast ui64 to string

func (flo *flow) cast_uint64(in uint64_chan) (out string_chan) {

	out = make(string_chan)

	go func() {
		<-flo.compiling

		for {
			uiv := <- in

			var s string
			if uiv.is_null == false { 
				s = strconv.FormatUint(uiv.uint64, 10)
			}
			out <- string_value{
				string:		s,
				is_null:	uiv.is_null,
			}

			flo = flo.next()
		}
	}()

	return out
}

//  op: is a ui64 value null?

func (flo *flow) is_null_uint64(in uint64_chan) (out bool_chan) {

	out = make(bool_chan)
	go func() {
		<-flo.compiling

		for {
			out <- &bool_value{
				bool:	(<-in).is_null,
			}

			flo = flo.next()
		}
	}()

	return out
}

//  op: is ui64 value not null?

func (flo *flow) is_not_null_uint64(in uint64_chan) (out bool_chan) {

	out = make(bool_chan)
	go func() {
		<-flo.compiling

		for {
			out <- &bool_value{
				bool:	(<-in).is_null == false,
			}

			flo = flo.next()
		}
	}()

	return out
}

//  is a ast node ui64 value?

func (a *ast) is_uint64() bool {

	switch a.yy_tok {
	case UINT64,
		MOD, MUL, DIV, ADD, SUB,
		PROJ_FLOW_SEQ,
		PROJ_OSX_EXIT_CODE,
		PROJ_OSX_PID,
		PROJ_OSX_WALL_DURATION,
		PROJ_OSX_USER_SEC,
		PROJ_OSX_USER_USEC,
		PROJ_OSX_SYS_SEC,
		PROJ_OSX_SYS_USEC:
		return true
	case CONDITIONAL:
		return a.right.next.is_uint64()
	}
	return false
}

//  Stringfy a ui64 value, possibly null

func (uv uint64_value) String() string {

	if uv.is_null {
		return "NULL"
	}
	return strconv.FormatUint(uv.uint64, 10)
}

//  ternary conditional operator (bool ? uint64: uint64)
func (flo *flow) cond3_uint64(
	in_test bool_chan,
	in_if_true,
	in_if_false uint64_chan,
) (out uint64_chan) {

	out = make(uint64_chan)

	go func() {
		<- flo.compiling

		for {
			var bv *bool_value
			var uv_t, uv_f uint64_value

			b_seen := false
			t_seen := false
			f_seen := false

			//  wait for test, if true and if false values
			for !b_seen || !t_seen || !f_seen {
				select {
					case bv = <- in_test:
						if b_seen {
							flo.offbeat("bv")
						}
						b_seen = true
					case uv_t = <- in_if_true:
						if t_seen {
							flo.offbeat("uvt")
						}
						t_seen = true
					case uv_f = <- in_if_false:
						if f_seen {
							flo.offbeat("uvf")
						}
						f_seen = true
				}
			}

			//  if test is null then ?: expression is null
			//  otherwise send true or false uint64.
			if bv.is_null {
				out <- uint64_value{is_null:true}
			} else {
				if bv.bool {
					out <- uv_t
				} else {
					out <- uv_f
				}
			}
			flo = flo.next()
		}
	}()
	return out
}
