package main

import (
	"regexp"
)

type compilation struct {

	root	*ast

	//  the first flow

	flo		*flow

	//  boolean logical comparison, constants and the "when" predicate.

	a2bool		map[*ast]bool_chan

	//  string concatenation, comparison, constants and projections
	//  of tuples

	a2str		map[*ast]string_chan

	//  unsigned 64bit int comparison, constants and projection 

	a2ui64		map[*ast]uint64_chan

	//  variations of the "run <command(...)", with or without "when"
	//  predicate, with or without (...) arguments.

	a2osx		map[*ast]osx_chan

	//  argument vector for "run <commmand>" statements  

	a2argv		map[*ast]argv_chan

	//  fanout targets for specific osx_chan records, like
	//  PROJ_OSX_EXIT_CODE, e.g.)  <command>$exit_code

	a2osxfo		map[*ast][]osx_chan		//  fanout osx records

	//  fanout string values from various projections

	a2strfo         map[*ast][]string_chan

	cmd2strfo		map[*command][]string_chan

	//  fanout targets of run command.

	cmd2osxfo		map[*command][]osx_chan


	//  number of operators running concurently in a single "flow"
	op_count	uint16
}

//  compile an abstract syntax tree into flow#1

func compile(root *ast) *flow {

	cmp := &compilation{
			root:		root,
			flo:		(*flow)(nil).new(),

			a2bool:		make(map[*ast]bool_chan),
			a2str:		make(map[*ast]string_chan),
			a2ui64:		make(map[*ast]uint64_chan),
			a2osx:		make(map[*ast]osx_chan),
			a2argv:		make(map[*ast]argv_chan),
			a2osxfo:	make(map[*ast][]osx_chan),
			a2strfo:        make(map[*ast][]string_chan),
			cmd2osxfo:	make(map[*command][]osx_chan),
			cmd2strfo:	make(map[*command][]string_chan),
	}
	cmp.compile(root)
	return cmp.flo
}

//  compile an binary, boolean relational operator over two strings, uint64s
//  or bools, e.g.)
//
//	NEQ/\
//		PROJ_OSX_TSV: blob_request_record.blob:
//		STRING ""	
//
//  Note:
//	Move to pass2, rewriting with explcit EQ_STRING, etc.

func (cmp *compilation) relop(a *ast) {

	flo := cmp.flo
	a2bool := cmp.a2bool
	a2str := cmp.a2str
	a2ui64 := cmp.a2ui64

	l := a.left
	r := a.right
	switch {
	case l.is_string() && r.is_string():
		a2bool[a] = relop_string[a.yy_tok](
				flo,
				a2str[a.left],
				a2str[a.right],
		)

	case l.is_uint64() && r.is_uint64():
		a2bool[a] = relop_uint64[a.yy_tok](
				flo,
				a2ui64[a.left],
				a2ui64[a.right],
		)
	case l.is_bool() && r.is_bool():
		a2bool[a] = relop_bool[a.yy_tok](
				flo,
				a2bool[a.left],
				a2bool[a.right],
		)
	default:
		a.corrupt(" %s: can not compile %s %s %s", a, l, a, r)
	}
}

//  compile a root abstract syntax tree into channels connecting the nodes.

func (cmp *compilation) compile(a *ast) {

	if a == nil {
		return
	}

	//  skip "define command[s]/tuple" statements.

	if a.yy_tok == DEFINE {
		cmp.compile(a.next)
		return
	}

	_c := func(format string, args...interface{}) {
		a.corrupt("compile: " + format, args...)
	}


	flo := cmp.flo
	a2osx := cmp.a2osx
	a2str := cmp.a2str
	a2ui64 := cmp.a2ui64
	a2bool := cmp.a2bool
	a2argv := cmp.a2argv
	a2osxfo := cmp.a2osxfo
	a2strfo := cmp.a2strfo
	cmd2osxfo := cmp.cmd2osxfo
	cmd2strfo := cmp.cmd2strfo

	//  fan out a RUN or RUN_TRUE node

	_run_fo := func(cmd *command) {

		//  fanout the results of a "run <command>(" statement

		rc := cmd.sref_count + cmd.ref_count

		if rc == 0 {
			flo.osx_sink(a2osx[a])
		} else {
			//  map command to fanout 

			if cmd2osxfo[cmd] != nil {
				_c("run command fanout exists: %s", cmd)
			}

			//  fanout osx record

			a2osxfo[a] = flo.osx_fo(a2osx[a], rc)
			cmd2osxfo[cmd] = a2osxfo[a]
		}
		flo.incr()	//  for extra downstream fanout of osx_value
	}

	//  compile from leaves to root

	cmp.compile(a.left)
	cmp.compile(a.right)

	switch a.yy_tok {
	case CAST_UINT64:
		a2str[a] = flo.cast_uint64(a2ui64[a.left])
	case CAST_BOOL:
		a2str[a] = flo.cast_bool(a2bool[a.left])
	case CAST_STRING:
		a2str[a] = flo.cast_string(a2str[a.left])
	case yy_TRUE:
		a2bool[a] = flo.const_true()
	case yy_FALSE:
		a2bool[a] = flo.const_false()
	
	case yy_STRING:
	case STRING:
		a2str[a] = flo.const_string(a.string)
	case UINT64:
		a2ui64[a] = flo.const_ui64(a.uint64)
	case ARGV:
		in := make([]string_chan, a.count)

		///  pass2 insures argv[] for command is always strings
		for n := a.left;  n != nil;  n = n.next {
			in[n.order-1] = a2str[n]
		}
		a2argv[a] = flo.argv(in)
	case LT, LTE, EQ, NEQ, GTE, GT:
		cmp.relop(a)
	case yy_OR:
		a2bool[a] = flo.bool2(
				or,
				a2bool[a.left],
				a2bool[a.right],
		)
	case yy_AND:
		a2bool[a] = flo.bool2(
				and,
				a2bool[a.left],
				a2bool[a.right],
		)
	case NOT:
		a2bool[a] = flo.not(a2bool[a.left])
	case CONCAT:
		a2str[a] = flo.concat(a2str[a.left], a2str[a.right])
	case MOD:
		a2ui64[a] = flo.mod_ui64(a2ui64[a.left], a2ui64[a.right])
	case ADD:
		a2ui64[a] = flo.add_ui64(a2ui64[a.left], a2ui64[a.right])
	case SUB:
		a2ui64[a] = flo.sub_ui64(a2ui64[a.left], a2ui64[a.right])
	case MUL:
		a2ui64[a] = flo.mul_ui64(a2ui64[a.left], a2ui64[a.right])
	case DIV:
		a2ui64[a] = flo.div_ui64(a2ui64[a.left], a2ui64[a.right])
	case WHEN:
		a2bool[a] = a2bool[a.left]
	case RUN:
		argv := a.left
		when := a.right
		cmd := a.command_ref

		//  set up argv for statement "run <command>{...}"

		if argv == nil {
			if when == nil {
				a2osx[a] = flo.osx_run_0(cmd)
			} else {
				a2osx[a] = flo.osx_run_w(cmd, a2bool[when])
			}
		} else {
			if when == nil {
				a2osx[a] = flo.osx_run_a(cmd, a2argv[argv])
			} else {
				a2osx[a] = flo.osx_run_aw(
						cmd,
						a2argv[argv],
						a2bool[when],
					)
			}
		}
		_run_fo(cmd)

	case RUN_TRUE:
		argv := a.left
		when := a.right
		cmd := a.command_ref

		//  set up argv for statement "run <command>(path="true"...}"

		if argv == nil {
			if when == nil {
				a2osx[a] = flo.osx_true_0()
			} else {
				a2osx[a] = flo.osx_true_w(a2bool[when])
			}
		} else {
			if when == nil {
				a2osx[a] = flo.osx_true_a(a2argv[argv])
			} else {
				a2osx[a] = flo.osx_true_aw(
						a2argv[argv],
						a2bool[when],
					)
			}
		}
		_run_fo(cmd)

	case FLOW:
		fcmd := a.command_ref

		a2str[a] = flo.osx_flow(fcmd)

		//  Note: pass2 insures ref_count > 0.  bugs be here!

		a2strfo[a] = flo.string_fo(a2str[a], fcmd.ref_count)
		cmd2strfo[fcmd] = a2strfo[a]
	case PROJ_OSX_EXIT_CODE:
		proj := a.proj_ref
		cmd := proj.sysatt_ref.command_ref
		fo := cmd2osxfo[cmd]
		a2ui64[a] = flo.osx_proj_exit_code(fo[proj.call_order-1])
	case PROJ_OSX_PID:
		proj := a.proj_ref
		cmd := proj.sysatt_ref.command_ref
		fo := cmd2osxfo[cmd]
		a2ui64[a] = flo.osx_proj_pid(fo[proj.call_order-1])
	case PROJ_OSX_USER_SEC:
		proj := a.proj_ref
		cmd := proj.sysatt_ref.command_ref
		fo := cmd2osxfo[cmd]
		a2ui64[a] = flo.osx_proj_user_sec(fo[proj.call_order-1])
	case PROJ_OSX_USER_USEC:
		proj := a.proj_ref
		cmd := proj.sysatt_ref.command_ref
		fo := cmd2osxfo[cmd]
		a2ui64[a] = flo.osx_proj_user_usec(fo[proj.call_order-1])
	case PROJ_OSX_SYS_SEC:
		proj := a.proj_ref
		cmd := proj.sysatt_ref.command_ref
		fo := cmd2osxfo[cmd]
		a2ui64[a] = flo.osx_proj_sys_sec(fo[proj.call_order-1])
	case PROJ_OSX_SYS_USEC:
		proj := a.proj_ref
		cmd := proj.sysatt_ref.command_ref
		fo := cmd2osxfo[cmd]
		a2ui64[a] = flo.osx_proj_sys_usec(fo[proj.call_order-1])
	case PROJ_OSX_START_TIME:
		proj := a.proj_ref
		cmd := proj.sysatt_ref.command_ref
		fo := cmd2osxfo[cmd]
		a2str[a] = flo.osx_proj_start_time(
				fo[proj.call_order-1],
		)
	case PROJ_OSX_WALL_DURATION:
		proj := a.proj_ref
		cmd := proj.sysatt_ref.command_ref
		fo := cmd2osxfo[cmd]
		a2ui64[a] = flo.osx_proj_wall_duration(fo[proj.call_order-1])
	case PROJ_OSX_WALL_DURATION_SECONDS:
		proj := a.proj_ref
		cmd := proj.sysatt_ref.command_ref
		fo := cmd2osxfo[cmd]
		a2str[a] = flo.osx_proj_wall_duration_seconds(
				fo[proj.call_order-1],
		)
	case PROJ_OSX_USER_SECONDS:
		proj := a.proj_ref
		cmd := proj.sysatt_ref.command_ref
		fo := cmd2osxfo[cmd]
		a2str[a] = flo.osx_proj_user_seconds(
				fo[proj.call_order-1],
		)
	case PROJ_OSX_SYS_SECONDS:
		proj := a.proj_ref
		cmd := proj.sysatt_ref.command_ref
		fo := cmd2osxfo[cmd]
		a2str[a] = flo.osx_proj_sys_seconds(
				fo[proj.call_order-1],
		)
	case PROJ_OSX_STDOUT:
		proj := a.proj_ref
		cmd := proj.sysatt_ref.command_ref
		fo := cmd2osxfo[cmd]
		a2str[a] = flo.osx_proj_Stdout(fo[proj.call_order-1])
	case PROJ_OSX_STDERR:
		proj := a.proj_ref
		cmd := proj.sysatt_ref.command_ref
		fo := cmd2osxfo[cmd]
		a2str[a] = flo.osx_proj_Stderr(fo[proj.call_order-1])
	case PROJ_OSX_TSV:
		proj := a.proj_ref
		cmd := proj.command_ref
		fo := cmd2osxfo[cmd]
		a2str[a] = flo.osx_proj_tsv(
				fo[proj.call_order-1],
				cmd,
				proj.att_ref,
		)
	case MATCH:
		re, err := regexp.Compile(a.right.string)
		if err != nil {
			_c("can not compile re: %s", a.right.string)
		}
		a2bool[a] = flo.match(a2str[a.left], re)
	case NOMATCH:
		re, err := regexp.Compile(a.right.string)
		if err != nil {
			_c("can not compile re: %s", a.right.string)
		}
		a2bool[a] = flo.nomatch(a2str[a.left], re)
	case IS_NULL_UINT64:
		a2bool[a] = flo.is_null_uint64(a2ui64[a.left])
	case IS_NULL_BOOL:
		a2bool[a] = flo.is_null_bool(a2bool[a.left])
	case IS_NULL_STRING:
		a2bool[a] = flo.is_null_string(a2str[a.left])
	case IS_NOT_NULL_STRING:
		a2bool[a] = flo.is_not_null_string(a2str[a.left])
	case IS_NOT_NULL_UINT64:
		a2bool[a] = flo.is_not_null_uint64(a2ui64[a.left])
	case IS_NOT_NULL_BOOL:
		a2bool[a] = flo.is_not_null_bool(a2bool[a.left])
	case CONDITIONAL:
		switch {
		case a.is_string():
			a2str[a] = flo.cond3_string(
					a2bool[a.left],
					a2str[a.right],
					a2str[a.right.next],
			)
		case a.is_uint64():
			a2ui64[a] = flo.cond3_uint64(
					a2bool[a.left],
					a2ui64[a.right],
					a2ui64[a.right.next],
			)
		case a.is_bool():
			a2bool[a] = flo.cond3_bool(
					a2bool[a.left],
					a2bool[a.right],
					a2bool[a.right.next],
			)
		default:
			_c("type not string, uint64 or bool")
		}

	case PROJ_FLOW_TSV_N:
		cmd := a.command_ref
		proj := a.proj_ref
		fo := cmd2strfo[cmd]

		a2str[a] = flo.proj_tsv_n(
				fo[proj.call_order-1],
				a2ui64[a.left],
			)
	case PROJ_OSX_STDOUT_TSV_N:
		cmd := a.command_ref
		proj := a.proj_ref
		fo := cmd2osxfo[cmd]

		a2str[a] = flo.proj_tsv_n(
				flo.osx_proj_Stdout(fo[proj.call_order-1]),
				a2ui64[a.left],
		)
		flo.incr()
	case PROJ_FLOW_SEQ:
		cmd := a.command_ref
		proj := a.proj_ref
		fo := cmd2strfo[cmd]
		a2ui64[a] = flo.proj_seq(fo[proj.call_order-1])
	case PROJ_FLOW_TSV_ATT:
		proj := a.proj_ref
		fo := cmd2strfo[proj.command_ref]
		a2str[a] = flo.proj_flow_tsv_att(proj, fo[proj.call_order-1])
	case KV_STORE:
		a2bool[a] = flo.kv_store(
				a2str[a.left],
				a2str[a.right],
				a.kv_ref,
		)

	case FLOQ, STMT_LIST, DEFINE:
	default:
		_c("can not compile ast")
	}

	switch a.yy_tok {
	case FLOW, yy_STRING, WHEN, STMT_LIST, DEFINE:
		//  no goop generated
	default:
		flo.incr()
	}

	if floq_trace_compile {
		trace("%s: op_count=%d", a, flo.op_count)
	}
	cmp.compile(a.next)
}
