package main

/*
 *  Synopsis:
 *	Validate abstract syntax tree after correctly parse by pass1.
 */

import (
	"errors"
	"os/exec"
	"slices"
	"fmt"
)

type pass2 struct {

	root	*ast

	osx		map[string]*ast		//  flow/fun statement

	/*
	 *  track ast projection nodes referenced in
	 *
	 *	run <command>
	 *	flow <command>
	 *
	 *  statements.
	 *
	 *  references can be in either the "when" clause or the argument
	 *  vector "[run|flow] command(args...)".
	 */
	osx_proj	map[string][]*ast

	//  "[run|flow] <command>"  statements
	osx_call	map[*command]*ast
}

//  depth first check of node pointers

func (p2 *pass2) plumb(a *ast) {

	if a == nil {
		return
	}
	if a.parent == nil {
		a.corrupt("parent is nil")
	}

	plumb_kid := func(what string, kid *ast) {
		if kid == nil {
			return
		}
		
		//  simple sanity tests

		if kid.parent == nil {
			kid.corrupt("parent is nil")
		}
		if kid.prev != nil {
			kid.corrupt("%s: prev %s not nil", what, kid.prev)
		}
		if kid.parent != a {
			kid.corrupt(
				"%s: parent %s not %s",
				what,
				kid.parent,
				a,
			)
		}
		p2.plumb(kid)
	}

	plumb_kid("left", a.left)
	plumb_kid("right", a.right)

	if a.prev != nil {	//  in middle of sibling list

		//  Note: can we test order?
		return
	}

	if a.prev != nil {
		p := a.prev
		if p.next == nil {
			p.corrupt("next is nil in sib list")
		}
		if p.next != a {
			p.corrupt("next is wrong sib: %s", a)
		}
	}

	for sib, prev := a.next, (*ast)(nil);  sib != nil;  sib = sib.next {
		if prev != nil {
			if sib.prev == nil {
				sib.corrupt("sib.prev sibling is nil")
			}
			if sib.prev != prev {
				sib.corrupt("prev sibling not %s", prev)
			}
		}
		p2.plumb(sib)
		prev = sib
	}
}

//  build map of "[flow|run] command(...)" nodes, indexed by command name.
//  each command can have only one "flow|run" statement..

func (p2 *pass2) walk_osx() {
	if p2.root.left == nil {
		return
	}

	for stmt := p2.root.left.left;  stmt != nil;  stmt = stmt.next {
		if stmt.yy_tok == RUN || stmt.yy_tok == FLOW {
			p2.osx[stmt.command_ref.name] = stmt
		}
	}
}

//  map commands in flow or run onto *ast node

func (p2 *pass2) map_osx(a *ast) error {
	if a == nil {
		return nil
	}
	if err := p2.map_osx(a.left);  err != nil {
		return err
	}
	if err := p2.map_osx(a.right);  err != nil {
		return err
	}

	if a.yy_tok == RUN || a.yy_tok == FLOW {
		cmd := a.command_ref

		if p2.osx_call[cmd] != nil {
			return a.error("flow/run more than once: %s", cmd.name)
		}
		p2.osx_call[cmd] = a
	}

	return p2.map_osx(a.next)
}

//  verify all projections of system attributes of a <command> occur
//  after "flow/run <command> ..."

func (p2 *pass2) osx_sysatt(a *ast) error {

	if a ==  nil {
		return nil
	}

	if err := p2.osx_sysatt(a.left);  err != nil {
		return err
	}
	if err := p2.osx_sysatt(a.right);  err != nil {
		return err
	}

	_e := func(format string, args...interface{}) error {
		return a.error("osx_sysatt: " + format, args...)
	}

	switch a.yy_tok {

	//  add projection to list of what references this "run".

	case PROJ_OSX_EXIT_CODE,
	     PROJ_OSX_PID,
	     PROJ_OSX_START_TIME,
	     PROJ_OSX_WALL_DURATION,
	     PROJ_OSX_USER_SEC,  PROJ_OSX_USER_USEC,
	     PROJ_OSX_SYS_SEC,  PROJ_OSX_SYS_USEC,
	     PROJ_OSX_STDOUT,
	     PROJ_OSX_STDERR:
		proj := a.proj_ref

		cmd := proj.sysatt_ref.command_ref
		ar := p2.osx_call[cmd]
		if ar == nil {
			return _e("sysatt command never called: %s", cmd.name)
		}
		pn := proj.String()
		if ar.yy_tok == FLOW {
			return _e("sysatt needs \"run\" not \"flow\": %s", pn)
		}

		//  Note: using line number doesn't seem correct!
		if ar.line_no >= a.line_no {
			return _e("sysatt called before run: %s", pn)
		}

		if len(p2.osx_proj[pn]) == 255 {
			return _e("too many sysatt ref: %s", pn)
		}

		//  append PROJ_OSX... ast node to array of sysatt
		//  references.
		p2.osx_proj[pn] = append(p2.osx_proj[pn], a)
	}
	return p2.osx_sysatt(a.next)
}

//  find all user defined projections of attribute *ast to
//  "flow/run <command>" statement

func (p2 *pass2) osx_att(a *ast) error {

	if a ==  nil {
		return nil
	}

	if err := p2.osx_att(a.left);  err != nil {
		return err
	}
	if err := p2.osx_att(a.right);  err != nil {
		return err
	}

	if a.yy_tok == PROJ_OSX_TSV {

		att := a.att_ref
		cmd := a.command_ref

		ar := p2.osx_call[cmd]
		if ar == nil {
			return fmt.Errorf("no flow/run for command: %s", cmd)
		}
		pn := att.String()
		if ar.line_no >= a.line_no {
			return fmt.Errorf(
				"run not after att: %s, near line %d",
				pn,
				a.line_no,
			)
		}

		if len(p2.osx_proj[pn]) >= 255 {
			return fmt.Errorf("too many attribute ref: %s", pn)
		}

		p2.osx_proj[pn] = append(p2.osx_proj[pn], a)
	}
	return p2.osx_att(a.next)
}

//  references to "<command>$" must occur after "run <command>(..."

func (p2 *pass2) osx_run_before(a *ast) error {

	if a == nil {
		return nil
	}

	_e := func(format string, args...interface{}) error {
		return a.error(format, args...)
	}

	_c := func(format string, args...interface{}) {
		a.corrupt("osx_run_before: " + format, args...)
	}

	switch a.yy_tok {

	//  project <command>$<sysatt>

	case PROJ_OSX_EXIT_CODE,
	     PROJ_OSX_PID,
	     PROJ_OSX_START_TIME,
	     PROJ_OSX_WALL_DURATION,
	     PROJ_OSX_USER_SEC,
	     PROJ_OSX_USER_USEC,
	     PROJ_OSX_SYS_SEC,
	     PROJ_OSX_SYS_USEC,
	     PROJ_OSX_STDOUT,
	     PROJ_OSX_STDERR:
	     	
		stmt := a.ancestor(FLOW)
		if stmt == nil {
			stmt = a.ancestor(RUN)
		}
		if stmt == nil {
			_c("%s: can not find flow or run ancestor")
		}

		/*
		 *  the command of the attribute must be called before
		 *  reference to the attribute 
		 *
		 *  do not want
		 *
		 *	run efg() where abc$exit_code == 0
		 *	run abc()
		 *
		 *  nor
		 *
		 *	run abc() where abc$exit_code == 0
		 */
		cmd := a.command_ref
		if p2.osx_call[cmd] == nil {
			return _e("command never called: %s", cmd)	
		}
	}
	if err := p2.osx_run_before(a.left);  err != nil {
		return err
	}
	if err := p2.osx_run_before(a.right);  err != nil {
		return err
	}
	if a.prev != nil {	//  in middle of sibling list
		return nil
	}

	for sib := a.next;  sib != nil;  sib = sib.next {
		if err := p2.osx_run_before(sib);  err != nil {
			return err
		}
	}
	return nil
}

func (p2 *pass2) error(format string, args...interface{}) error {

	return fmt.Errorf("pass2: " + format, args...)
}

//  find cyclic dependencies.

func (p2 *pass2) stmt_cycle() error {

	for stmt := p2.root.left.left;  stmt != nil;  stmt = stmt.next {
		
		if stmt.yy_tok != RUN || stmt.yy_tok != FLOW {
			continue
		}

		//  check dependencies in (argv[])

		if err := p2.osx_run_before(stmt.left);  err != nil {
			return err
		}

		//  check dependencies in "when" clause

		if err := p2.osx_run_before(stmt.right);  err != nil {
			return err
		}
	}

	return nil
}

func (p2 *pass2) look_path(a *ast) error {

	if a == nil {
		return nil
	}
	if err := p2.look_path(a.left);  err != nil {
		return err
	}
	if err := p2.look_path(a.right);  err != nil {
		return err
	}
	if a.yy_tok == RUN || a.yy_tok == FLOW {
		cmd := a.command_ref
		look_path, err := exec.LookPath(cmd.path)
		if err != nil {
			return p2.error(
				"LookPath(%s) failed: %s",
				cmd.path,
				err,
			)
		}
		cmd.look_path = look_path
		//  set argv[0] == path to executable
		cmd.args = slices.Insert(cmd.args, 0, look_path)
	}
	return p2.look_path(a.next)
}

func (p2 *pass2) run_parent_argv(a *ast) {

	if a == nil {
		return
	}
	p2.run_parent_argv(a.left)
	p2.run_parent_argv(a.right)
	if a.yy_tok == ARGV {
		p := a.parent
		if p.yy_tok != RUN {
			a.corrupt("parent not RUN: %s", a.parent)
		}
		cmd := p.command_ref
		if cmd == nil {
			a.corrupt("parent command_ref is nil: %s", p)
		}
	}
	p2.run_parent_argv(a.next)
}

//  all args to command must be strings

func (p2 *pass2) argv_is_string(a *ast) error {
	if a == nil {
		return nil
	}
	if err := p2.argv_is_string(a.left);  err != nil {
		return err
	}
	if err := p2.argv_is_string(a.right);  err != nil {
		return err
	}
	if a.yy_tok == ARGV {
		for arg := a.left;  arg != nil;  arg = arg.next {
			if arg.is_string() == false {
				return a.error(
					"arg #%d not string: %s",
					arg.order,
					arg,
				)
			}
		}
	}
	return p2.argv_is_string(a.next)
}

//  rewrite "::<type>" nodes to particular type: bool, uint64, string

func (p2 *pass2) cast(a *ast) error {

	if a == nil {
		return nil
	}
	if err := p2.cast(a.left);  err != nil {
		return err
	}
	if err := p2.cast(a.right);  err != nil {
		return err
	}
	if a.yy_tok == CAST {
		l := a.left
		switch {
		case l.is_uint64():
			a.yy_tok = CAST_UINT64
		case l.is_bool():
			a.yy_tok = CAST_BOOL
		case l.is_string():
			a.yy_tok = CAST_STRING
		default:
			a.corrupt("CAST: unknown left type: %s", l)
		}
	}
	return p2.cast(a.next)
}

//  rewrite "IS NULL" nodes for particular type: string, uint64, bool

func (p2 *pass2) is_null(a *ast) {

	if a == nil {
		return
	}
	p2.is_null(a.left)
	p2.is_null(a.right)

	l := a.left
	switch a.yy_tok {
	case IS_NULL:
		switch {
		case l.is_string():
			a.yy_tok = IS_NULL_STRING
		case l.is_uint64():
			a.yy_tok = IS_NULL_UINT64
		case l.is_bool():
			a.yy_tok = IS_NULL_BOOL
		}
	case IS_NOT_NULL:
		switch {
		case l.is_string():
			a.yy_tok = IS_NOT_NULL_STRING
		case l.is_uint64():
			a.yy_tok = IS_NOT_NULL_UINT64
		case l.is_bool():
			a.yy_tok = IS_NOT_NULL_BOOL
		}
	}
	p2.is_null(a.next)
}

func (p2 *pass2) parse_set(a *ast) error {

	if a == nil {
		return nil
	}
	if a.parent == nil {
		a.corrupt("a.parent is nil")
	}

	//  cheap sanity checks

	if a.parent.yy_tok != DEFINE && a.parent.yy_tok != yy_SET {
		a.corrupt("a.parent not DEFINE nor yy_SET")
	}
	s := a.set_ref
	if s == nil {
		a.corrupt("a.set_ref is nil")
	}
	for ele := a.left;  ele != nil;  ele = ele.next {

		switch ele.yy_tok {
		case yy_TRUE, yy_FALSE:
			err := s.add_bool(ele.name, ele.bool)
			if err != nil {
				return err
			}
		case UINT64:
			err := s.add_uint64(ele.name, ele.uint64)
			if err != nil {
				return err
			}
		case STRING:
			err := s.add_string(ele.name, ele.string)
			if err != nil {
				return err
			}
		case ARRAY:
			arr := make([]string, ele.count)

			//  build a slice of strings
			//  walk through the components of the 
			for com := ele.left;  com != nil;  com = com.next {
				if com.yy_tok != STRING {
					com.corrupt(
						"unknown array component: %s",
						com,
					)
				}
				arr[com.order-1] = com.string
			}
			err := s.add_array(ele.name, arr)
			if err != nil {
				return err
			}
		case yy_SET:
			//  parse elements of set before this set
			if err := p2.parse_set(ele);  err != nil {
				return err
			}
		default:
			ele.corrupt("unexpected element: %s", ele)
		}
	}

	return nil
}

func (p2 *pass2) parse_sets(root *ast) error {

	_c := func(format string, args...interface{}) {
		root.corrupt("parse_sets(): " + format, args...)
	}

	//  cheap sanity tests of tree
	if root.left == nil {
		_c("root.left is nil")
	}

	if root.left.yy_tok != STMT_LIST {
		_c("root.left != STMT_LIST: %s", yy_name(root.left.yy_tok))
	}
	if root.left.left == nil {
		_c("root.left.left is nil")
	}
		
	for stmt := root.left.left;  stmt != nil;  stmt = stmt.next {
		if stmt.yy_tok != DEFINE {
			continue
		}

		//  parse the outer mst set of "define set <name> as {...}"

		aset := stmt.left
		if aset == nil {
			_c("stmt.left is nil")
		}

		if aset.yy_tok != yy_SET {
			continue
		}
		if aset.set_ref == nil {
			_c("stmt.set_reft is nil: %s", aset)
		}

		if err := p2.parse_set(aset);  err != nil {
			return err
		}
	}
	return nil;
}

//  simple sanity tests for map[string]string expressions

func (p2 *pass2) frisk_map_s2s(a *ast) {

	if a == nil {
		return
	}
	p2.frisk_map_s2s(a.left)
	p2.frisk_map_s2s(a.right)

	if a.yy_tok == MAP_S2S_REF {
		yy_tok := a.parent.yy_tok

		switch yy_tok {

		case EXISTS, PUT, GET_MAP_S2S:

		default:
			a.corrupt("bad parent: %s", yy_name(yy_tok))
		}
	}
	p2.frisk_map_s2s(a.next)
}

/*
 *  Insure every flow invocations has at least one reference.
 *
 *  Note:
 *	Typically not referering to flow tuples is a dumb errror, bit required.
 *	What is the flow only has a side-effect?
 *
 *	What if reference is just to <flow>$sys_att and not to tuple.
 *	Feels like a bug.
 */

func (p2 *pass2) flow_ref_count(a *ast) (err error) {

	if a == nil {
		return nil 
	}
	if err = p2.flow_ref_count(a.left);  err != nil {
		return err
	}
	if err = p2.flow_ref_count(a.right);  err != nil {
		return err
	}
	if a.yy_tok != FLOW {
		return p2.flow_ref_count(a.next)
	}
	cmd := a.command_ref
	if cmd == nil {
		a.corrupt("command_ref==nil")
	}
	if cmd.ref_count == 0 {
		return fmt.Errorf("flow not referenced: %s", cmd)
	}
	return nil
}

/*
 *  Insure two different "put <expr> to <s2s>[...]" to same map_s2s_ref
 */

func (p2 *pass2) put_twice(root *ast) (err error) {

	s2s := make(map[*map_s2s]bool)

	var walk func(*ast)error

	walk = func(a *ast) error {
		if a == nil {
			return nil
		}
		if err = walk(a.left);  err != nil {
			return err
		}
		if err = walk(a.right);  err != nil {
			return err
		}
		if a.yy_tok == PUT {
			sref := a.map_s2s_ref
			if sref == nil {
				a.corrupt("sref==nil")
			}
			if s2s[sref] {
				return fmt.Errorf(
					"put to \"%s\" again, near line %d",
					sref.name,
					a.line_no,
				)
			}
			s2s[sref] = true
		}
		return walk(a.next)
	}
	return walk(root)
}

//  Note:  move func back to inside p2.flow_depends()!

func (p2 *pass2) is_cmd_PROJECT(a *ast) bool {
	switch a.yy_tok {
	case
		PROJ_FLOW_SEQ,
		PROJ_FLOW_TSV_N,
		PROJ_FLOW_TSV_ATT,
		PROJ_OSX_EXIT_CODE,
		PROJ_OSX_PID,
		PROJ_OSX_START_TIME,
		PROJ_OSX_STDERR,
		PROJ_OSX_STDOUT_TSV_N,
		PROJ_OSX_STDOUT,
		PROJ_OSX_SYS_SEC,
		PROJ_OSX_SYS_USEC,
		PROJ_OSX_TSV_N,
		PROJ_OSX_TSV,
		PROJ_OSX_USER_SEC,
		PROJ_OSX_USER_USEC,
		PROJ_OSX_WALL_DURATION:
		return true
	}
	return false
}

//  insure every command_ref depends on "flow command()"

func (p2 *pass2) flow_depends(root *ast) error {
	
	depends := make(rel2_strXstr) 

	flow_name := ""

	//  build dependency relation between map projections.

	var cmd_depends func(*ast)
	cmd_depends = func(a *ast) {
		switch {
		case a == nil:
			return
		case a.yy_tok == FLOW:
			flow_name = a.name
		case p2.is_cmd_PROJECT(a):
			run := a.ancestor(RUN)
			if run != nil {
				depends.add(run.name, a.command_ref.name)
			}
		}
		cmd_depends(a.left)
		cmd_depends(a.right)
		cmd_depends(a.next)
	}

	cmd_depends(root)

	if depends.is_dag() == false {
		return errors.New("cycles in run command processes")
	}

	depends.add(flow_name, flow_name)

	var run2flow func(*ast) error

	//  is every projection dependent on the flow

	run2flow = func(a *ast) error {

		if a == nil {
			return nil
		}
		if a.yy_tok == RUN && !depends.reaches(a.name, flow_name) {
			return fmt.Errorf(
				"command can not reach flow: %s !-> %s",
				a.name,
				flow_name,
			)
		}
		if err := run2flow(a.left);  err != nil {
			return err
		}
		if err := run2flow(a.right);  err != nil {
			return err
		}
		if err := run2flow(a.next);  err != nil {
			return err
		}
		return nil
	}

	return run2flow(root)
}

//  frisk&optimize abstract syntax tree compiled by pass1 (yacc grammar)

func xpass2(root *ast) error {

	if root == nil {
		return errors.New("root is nil")
	}

	if root.yy_tok != FLOQ {
		root.corrupt("root not yy FLOQ")
	}
	if root.parent != nil {
		root.corrupt("parent of root not nil: %s", root.parent)
	}
	if root.left == nil {
		return nil
	}
	if root.left.parent != root {
		root.corrupt("left: parent not root: %s", root.left)
	}
	if root.left.yy_tok != STMT_LIST {
		root.corrupt("left: not STMT_LIST: %s", root.left)
	}

	if root.right != nil {
		root.corrupt("root.right not nil: %s", root.right)
	}

	p2 := &pass2{
		root:		root,
		osx:		make(map[string]*ast),
		osx_call:	make(map[*command]*ast),
		osx_proj:	make(map[string][]*ast),
	}

	p2.plumb(root.left)
	p2.plumb(root.right)

	if err := p2.parse_sets(root);  err != nil {
		return err
	}

	//  build a map of "flow/run <command" nodes

	if err := p2.map_osx(root);  err != nil {
		return err
	}

	if err := p2.flow_ref_count(root);  err != nil {
		return err
	}

	if err := p2.put_twice(root);  err != nil {
		return err
	}

	p2.walk_osx()

	p2.is_null(root)	//  rewrite "IS NULL" ops
	p2.frisk_map_s2s(root)	//  sanity test of various map expression

	if err := p2.stmt_cycle();  err != nil {
		return err
	}

	//  resolve file system paths to executables in COMMAND_REF nodes

	if err := p2.look_path(root);  err != nil {
		return err
	}

	//  verify <command>$sysatt expressions after "run <command>"
	//  statements.

	if err := p2.osx_sysatt(root);  err != nil {
		return err
	}

	//  verify <command>.attribute expressions after "flow|run <command>"
	//  statements.

	if err := p2.osx_att(root);  err != nil {
		return err
	}

	if err := p2.cast(root);  err != nil {
		return err
	}

	//  all arguments to argv must be a string
	if err := p2.argv_is_string(root);  err != nil {
		return err
	}

	//  every command or flow reference traces back to statement
	//  "flow <command();"

	if err := p2.flow_depends(root);  err != nil {
		return err
	}

	//  insure every flow tuple is refered.

	if err := p2.flow_ref_count(root);  err != nil {
		return err
	}

	p2.run_parent_argv(root)

	/*
	 *  second pass check of tree plumbing, always implies corruption
	 *
	 *  Note:
	 *	would be nice to specify error occured in after rewiring
	 */

	p2.plumb(root.left)
	p2.plumb(root.right)
	return nil
}
