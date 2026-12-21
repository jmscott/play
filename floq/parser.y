/*
 *  Synopsis:
 *	Build an abstract syntax tree for "floq" language.
 *  Note:
 *	-  ponder using null elements as placehoders in args[] array in
 *	   "define command" statement:
 *
 *		define command abc as {
 *			...
 *			args: ["arg1", null, "args3"]
 *
 *		on invocation, the null place holders would be replaced
 *		elements in the argv[] of the 
 *
 *			run abc("arg2", "arg4");
 *
 *		and any remaining args would still be appended to wnd of
 *		argv[].
 *
 *	-  ponder a new statement
 *
 *		splice "path/to/*.floq";
 *
 *	-  add action "floq keywords" to list language keywords.
 *
 *	-  can we relax the requirement that a "run <command>(..." must occur
 *	   before a projection of "<command>"?  why not just reorder the run
 *	   call order?
 *
 *	-  func lookahead() ignores eof.  that is not correct.
 */

%{
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"unicode"
)

const max_name_rune_count = 127

func init() {

	//  sanity test for mapping yy tokens to name

	if yyToknames[3] != "__MIN_YYTOK" {
		die("yyToknames[3]!=__MIN_YYTOK: correct yacc command?")
	}

	//  simple sanity test
	for i, nm := range yyToknames[4:] {
		if yy_name(yy_name2tok(nm)) != nm {
			die("yy_name != yy_tok: %s@%d", nm, i + 4)
		}
	}
}
%}

%union {
	ast		*ast
	name		string
	string
	uint64
	command_ref	*command
	tuple_ref	*tuple
	sysatt		*sysatt
	kv_ref		*kv_cache
}

//  lowest numbered yytoken.  must be first in list.
%token	__MIN_YYTOK
%token	FLOQ  FLOW
%token	RUN  RUN_TRUE  
%token	ARGV  ARRAY
%token	yy_SET
%token	KV_STORE  KVCACHE
%token	COMMAND  COMMANDS  COMMAND_LIST  COMMAND_REF  FLOW_REF
%token	TUPLE  TUPLE_REF
%token	DEFINE   SHARED  AS
%token	EXPAND_ENV
%token	STMT_LIST
%token	UINT64  STRING  NAME  NAME_LIST
%token	yy_TRUE  yy_FALSE  yy_BOOL  yy_AND  yy_OR  NOT  yy_EMPTY
%token	yy_STRING  CAST
%token	EQ  NEQ  GT  GTE  LT  LTE  MATCH  NOMATCH
%token	CONCAT
%token	WHEN
%token  CONDITIONAL
%token	PROJ_OSX_STDOUT_TSV_N
%token	PROJ_FLOW_TSV_ATT
%token	MOD  MUL  DIV  ADD  SUB
%token	MAP  KV_REF
%token	PARSE_ERROR

//  project system rusage variables of <commamd>$<var>

%token	PROJ_OSX_EXIT_CODE
%token	PROJ_OSX_PID
%token	PROJ_OSX_START_TIME
%token	PROJ_OSX_WALL_DURATION  PROJ_OSX_WALL_DURATION_SECONDS
%token	PROJ_OSX_USER_SEC  PROJ_OSX_USER_USEC  PROJ_OSX_USER_SECONDS
%token	PROJ_OSX_SYS_SEC  PROJ_OSX_SYS_USEC  PROJ_OSX_SYS_SECONDS
%token	PROJ_OSX_STDOUT  PROJ_OSX_STDERR
%token	PROJ_OSX_TSV  PROJ_OSX_TSV_N
%token	PROJ_FLOW_TSV_N
%token	PROJ_FLOW_SEQ

%token	CAST_BOOL  CAST_UINT64  CAST_STRING
%token	yy_IS  yy_NULL
%token	IS_NULL  IS_NULL_UINT64  IS_NULL_STRING  IS_NULL_BOOL
%token	IS_NOT_NULL  IS_NOT_NULL_UINT64  IS_NOT_NULL_STRING  IS_NOT_NULL_BOOL

%type	<uint64>	UINT64		
%type	<string>	STRING  name
%type	<name>		NAME
%type	<ast>		NAME_LIST  name_list
%type	<ast>		kv_store
%type	<ast>		string
%type	<ast>		flow
%type	<ast>		arg_list
%type	<ast>		jset  element  element_list
%type	<ast>		array  component_list
%type	<ast>		constant  expr
%type	<ast>		stmt  stmt_list
%type	<ast>		value
%type	<command_ref>	COMMAND_REF  FLOW_REF
%type	<tuple_ref>	TUPLE_REF
%type	<kv_ref>	KV_REF

%right			'?'  ':'
%left			yy_OR
%left			yy_AND
%left			EQ  NEQ  GT  GTE  LT  LTE  MATCH  NOMATCH
%left			ADD  SUB  CONCAT
%left			MOD  MUL  DIV
%right			yy_IS  NOT  EXISTS  EXPAND_ENV  CAST

%%

flow:
	  stmt_list
	  {
		lex := yylex.(*yyLexState)

		$1.parent = lex.ast_root
		lex.ast_root.left = $1
	  }
	;

string:
	  STRING
	  {
	  	$$ = yylex.(*yyLexState).ast(STRING)
		$$.string = $1
	  }
	|
	  EXPAND_ENV  string
	  {
		$2.string = os.ExpandEnv($2.string)
		$$ = $2
	  }
	;

constant:
	  UINT64
	  {
	  	$$ = yylex.(*yyLexState).ast(UINT64)
		$$.uint64 = $1
	  }
	|
	  string
	|
	  yy_TRUE
	  {
	  	a := yylex.(*yyLexState).ast(yy_TRUE)
		a.bool = true

		$$ = a
	  }
	|
	  yy_FALSE
	  {
	  	a := yylex.(*yyLexState).ast(yy_FALSE)
		a.bool = false

	  	$$ = a
	  }
	;

expr:
	  constant
	|
	  expr  CAST  NAME  %prec CAST
	  {
	  	lex := yylex.(*yyLexState)

		//  Note: not clear why $3 not jset to parsed name?!

		if lex.name == "text" {
			lex.error("cast as \"string\", not \"text")
		} else {
			lex.error("unknown cast: %s", lex.name)
		}
		return 0
	  }
	|
	  expr  CAST  yy_STRING  %prec CAST
	  {
	  	lex := yylex.(*yyLexState)

		expr := $1

	  	$$ = lex.ast(CAST, expr, lex.ast(yy_STRING))
	  }
	|
	  /*
	   *  Project a system attribute associated with a "run <comman>("
	   *  invocation.  For example, abc$exit_code.
	   */
	  COMMAND_REF  '$'  {
	  	yylex.(*yyLexState).name_is_name = true
	  }  name {
	  	lex := yylex.(*yyLexState)

		a := lex.project_osx_sys($4, $1)
		if a == nil {
			return 0
		}
		$$ = a
	  }
	|
	  NAME  '.'  {
		lex := yylex.(*yyLexState)
		lex.error("projection: unknown command: '%s.'", lex.name)
		return 0

		$$ = nil
	  }
	|
	  COMMAND_REF  '.'  {
	  	yylex.(*yyLexState).name_is_name = true
	  }  name {
	  	lex := yylex.(*yyLexState)
		cmd := $1
		name := $4
		tup := cmd.tuple_ref

		if tup == nil {
			lex.error("no tuple defined for command: %s", cmd)
			return 0
		}
		att := tup.atts[name]
		if att == nil {
			lex.error("no attribute '%s' of command %s", name, cmd)
			return 0
		}

		cmd.ref_count++
		a := lex.ast(PROJ_OSX_TSV)
		a.proj_ref = &projection{
			command_ref:	cmd,
			call_order: cmd.ref_count,
			att_ref:	att,
		}
		a.command_ref = cmd
		a.att_ref = att
		a.name = cmd.name
		$$ = a

		$$ = a
	  }
	|
	  COMMAND_REF  '['  expr  ']'
	  {
	  	lex := yylex.(*yyLexState)

		cmd := $1
		idx := $3

		if idx.is_uint64() == false {
			lex.error("%s[]: index is not uint64", cmd)
			return 0
		}

		a := lex.ast(PROJ_OSX_STDOUT_TSV_N, idx)

		a.command_ref = cmd
		cmd.ref_count++
		a.proj_ref = &projection{
			command_ref:	cmd,
			call_order: cmd.ref_count,
		}
		a.name = cmd.name
		$$ = a
	  }
	|
	  FLOW_REF  '['  expr  ']'
	  {
	  	lex := yylex.(*yyLexState)
		cmd := $1
		idx := $3

		cmd.ref_count++
		a := lex.ast(PROJ_FLOW_TSV_N, idx)
		a.proj_ref = &projection{
			command_ref:	cmd,
			call_order:	cmd.ref_count,
		}
		a.command_ref = cmd
		a.name = cmd.name

		$$ = a
	  }
	|
	  FLOW_REF  '.'  {
	  	yylex.(*yyLexState).name_is_name = true
	  }  name {
	  	lex := yylex.(*yyLexState)
		cmd := $1
		name := $4
		tup := cmd.tuple_ref

		if tup == nil {
			die("tuple ref is nil in command: %s", cmd)
		}
		att := tup.atts[name]
		if att == nil {
			lex.error(
				"no attribute '%s' of flow command %s",
				name,
				cmd,
			)
			return 0
		}

		cmd.ref_count++
		a := lex.ast(PROJ_FLOW_TSV_ATT)
		a.proj_ref = &projection{
			command_ref:	cmd,
			att_ref:	att,
			call_order: cmd.ref_count,
		}
		a.command_ref = cmd
		a.name = a.proj_ref.String()
		$$ = a
	  }
	|
	  FLOW_REF  '$'  {
	  	yylex.(*yyLexState).name_is_name = true
	  }  name  {
	  	lex := yylex.(*yyLexState)
		lex.name_is_name = false
		cmd := $1
		att := $4

		var yy_tok int
		switch att {
		case "flow_seq":
			yy_tok = PROJ_FLOW_SEQ
		default:
			lex.error("%s$: unknown sys attribute: %s", cmd , att)
		}
		cmd.ref_count++
		a := lex.ast(yy_tok);
		a.command_ref = cmd
		a.proj_ref = &projection{
				command_ref:	cmd,
				call_order:	cmd.ref_count,
		}

		$$ = a
	  }
	|
	  kv_store
	|
	  expr  yy_AND  expr
	  {
		$$ = yylex.(*yyLexState).new_bin_op(yy_AND, $1, $3)
		if $$ == nil {
			return 0
		}
	  }
	|
	  expr  yy_OR  expr
	  {
		$$ = yylex.(*yyLexState).new_bin_op(yy_OR, $1, $3)
		if $$ == nil {
			return 0
		}
	  }
	|
	  expr  LT  expr
	  {
		$$ = yylex.(*yyLexState).new_bin_op(LT, $1, $3)
		if $$ == nil {
			return 0
		}
	  }
	|
	  expr  LTE  expr
	  {
		$$ = yylex.(*yyLexState).new_bin_op(LTE, $1, $3)
		if $$ == nil {
			return 0
		}
	  }
	|
	  expr  EQ  expr
	  {
		$$ = yylex.(*yyLexState).new_bin_op(EQ, $1, $3)
		if $$ == nil {
			return 0
		}
	  }
	|
	  expr  NEQ  expr
	  {
		$$ = yylex.(*yyLexState).new_bin_op(NEQ, $1, $3)
		if $$ == nil {
			return 0
		}
	  }
	|
	  expr  GTE  expr
	  {
		$$ = yylex.(*yyLexState).new_bin_op(GTE, $1, $3)
		if $$ == nil {
			return 0
		}
	  }
	|
	  expr  GT  expr
	  {
		$$ = yylex.(*yyLexState).new_bin_op(GT, $1, $3)
		if $$ == nil {
			return 0
		}
	  }
	|
	  //  =~ regex operator
	  expr  MATCH  expr
	  {
		$$ = yylex.(*yyLexState).new_bin_op(MATCH, $1, $3)
		if $$ == nil {
			return 0
		}
	  }
	|
	  //  !~ regex operator
	  expr  NOMATCH  expr
	  {
		$$ = yylex.(*yyLexState).new_bin_op(NOMATCH, $1, $3)
		if $$ == nil {
			return 0
		}
	  }
	|
	  expr  CONCAT  expr
	  {
		$$ = yylex.(*yyLexState).new_bin_op(CONCAT, $1, $3)
		if $$ == nil {
			return 0
		}
	  }
	|
	  expr  MOD  expr
	  {
		$$ = yylex.(*yyLexState).new_bin_op(MOD, $1, $3)
		if $$ == nil {
			return 0
		}
	  }
	|
	  expr  MUL  expr
	  {
		$$ = yylex.(*yyLexState).new_bin_op(MUL, $1, $3)
		if $$ == nil {
			return 0
		}
	  }
	|
	  expr  DIV  expr
	  {
		$$ = yylex.(*yyLexState).new_bin_op(DIV, $1, $3)
		if $$ == nil {
			return 0
		}
	  }
	|
	  expr  SUB  expr
	  {
		$$ = yylex.(*yyLexState).new_bin_op(SUB, $1, $3)
		if $$ == nil {
			return 0
		}
	  }
	|
	  expr  ADD  expr
	  {
		$$ = yylex.(*yyLexState).new_bin_op(ADD, $1, $3)
		if $$ == nil {
			return 0
		}
	  }
	|
	  NOT  expr  %prec NOT
	  {
		$$ = yylex.(*yyLexState).new_uni_op(NOT, $2)
		if $$ == nil {
			return 0
		}
	  }
	|
	  expr  yy_IS  yy_NULL  %prec yy_IS
	  {
	  	$$ = yylex.(*yyLexState).new_uni_op(IS_NULL, $1)
		if $$ == nil {
			return 0
		}
	  }
	|
	  expr  yy_IS  NOT  yy_NULL  %prec yy_IS
	  {
	  	$$ = yylex.(*yyLexState).new_uni_op(IS_NOT_NULL, $1)

		if $$ == nil {
			return 0
		}
	  }
	|
	  '('  expr  ')'
	  {
	  	$$ = $2
	  }
	|
	  expr  '?'  expr  ':'  expr
	  {
	  	lex := yylex.(*yyLexState)

		test := $1
		if_true := $3
		if_false := $5

		if test.is_bool() == false {
			lex.error("test in terney ?: is not bool")
			return 0
		}
		//  result conditions must be same data type
		switch {

		//  both true/false expresions must be of the same type

		case if_true.is_bool() && if_false.is_bool():
		case if_true.is_uint64() && if_false.is_uint64():
		case if_true.is_string() && if_false.is_string():

		default:
			lex.error("conditional ?: if true/false types not same")
			return 0
		}

		cond := lex.ast(CONDITIONAL)

		cond.push_left(test)
		cond.push_right(if_true)
		cond.push_right(if_false)
		
		$$ = cond
	  }
	;

name:
	  NAME
	  {
	  	lex := yylex.(*yyLexState)

		lex.name_is_name = false
	  	$$ = lex.name 
	  }
	|
	  COMMAND_REF
	  {
	  	lex := yylex.(*yyLexState)
		lex.error("expected name, got command: %s", $1.name)

		return 0
	  }
	|
	  FLOW_REF
	  {
	  	lex := yylex.(*yyLexState)
		lex.error("expected name, got flow: %s", $1.name)

		return 0
	  }
	|
	  TUPLE_REF
	  {
	  	lex := yylex.(*yyLexState)
		lex.error("expected name, got tuple: %s", $1.name)

		return 0
	  }
	;

value:
	  constant
	|
	  jset
	|
	  array
	;

element:
	  name  ':'  value
	  {
	  	lex := yylex.(*yyLexState)
		if lex.add_name_element($1, $3) != nil {
			return 0
		}
	  	$3.name = $1
		$$ = $3
	  }
	;

//  Note: checking for duplicates?!!

element_list:
	  element
	  {
	  	$$ = yylex.(*yyLexState).ast(yy_SET, $1)
		$$.set_ref = new_set()
	  }
	|
	  element_list  ','  element
	  {
		$1.push_left($3)
	  }
	;

//  only string vectors.

component_list:
	  /*  empty  */
	  {
	  	$$ = yylex.(*yyLexState).ast(ARRAY)
	  }
	|
	  string
	  {
		lex := yylex.(*yyLexState)

		lex.array_ref = make([]string, 1)
		lex.array_ref[0] = $1.string

	  	$$ = yylex.(*yyLexState).ast(ARRAY, $1)
		$$.array_ref = lex.array_ref
	  }
	|
	  component_list  ','  string
	  {
		lex := yylex.(*yyLexState)

		lex.array_ref = append(lex.array_ref, $3.string)
		lex.array_ref[len(lex.array_ref)-1] = $3.string

		$$.array_ref = lex.array_ref
		$1.push_left($3)
	  }
	;

array:
	  '['  {
	  	yylex.(*yyLexState).array_ref = make([]string, 1)

	  }  component_list  ']'
	  {
	  	$$ = $3
	  }
	;

jset:
	  '{' {

	  	yylex.(*yyLexState).push_set()

	  }  element_list  '}'
	  {
	  	yylex.(*yyLexState).pop_set()

	  	$$ = $3
	  }
	;

name_list:
	  name
	  {
	  	lex := yylex.(*yyLexState)

		nm := lex.ast(NAME)
		nm.string = $1
		nm.name = nm.string
		nml := lex.ast(NAME_LIST)
		nml.push_left(nm)

		$$ = nml
	  }
	|
	  name_list  ','  name
	  {
		lex := yylex.(*yyLexState)

		nm := lex.ast(NAME)
		nm.string = $3
		nm.name = nm.string

		nml := $1
		nml.push_left(nm)

		$$ = nml
	  }
	;

stmt:
	  DEFINE  yy_SET  name  AS jset
	  {
		lex := yylex.(*yyLexState)

		define := lex.ast(DEFINE, $5)
		define.left.name = $3

	  	$$ = define
	  }
	|
	  DEFINE  TUPLE  name  AS  jset
	  {
	  	var err error

	  	lex := yylex.(*yyLexState)

		name := $3
		jset := $5

	  	define := lex.ast(DEFINE, lex.ast(TUPLE), jset)

		tup := define.left
		tup.name = name
		tup.tuple_ref, err = (*tuple)(nil).new(name, jset)
		if err != nil {
			lex.error("tuple %s: %s", name, err)
			return 0
		}

		//  Note:  why project $<string>3 instead of tup.name?

		lex.name2ast[name] = tup
		lex.name2tuple[name] = tup.tuple_ref

		$$ = define
	  }
	|
	  DEFINE  COMMAND  name  AS  jset
	  {
	  	lex := yylex.(*yyLexState)

		define := lex.define_command($3, $5)
		if define == nil {
			return 0
		}
		$$ = define
	  }
	|
	  DEFINE  COMMAND  name  '.'  name
	  {
	  	yylex.(*yyLexState).error("unknown tuple in define: \"%s\"", $5)
		return 0
	  }
	|
	  DEFINE  COMMANDS  '('  name_list  ')'  AS  jset
	  {
	  	lex := yylex.(*yyLexState)

		cmds := lex.define_commands($4, $7)
		if cmds == nil {
			return 0
		}
		$$ = cmds
	  }
	|
	  DEFINE  COMMAND  '('
	  {
	  	yylex.(*yyLexState).error("did you mean \"define commands\"")
		return 0
	  }
	|
	  DEFINE  COMMAND  name  '.'  TUPLE_REF  AS  jset
	  {
	  	lex := yylex.(*yyLexState)
		name := $3
		jset := $7

	  	define := lex.ast(DEFINE, lex.ast(COMMAND), jset)

		cmd := define.left
		cmd.name = name
		cmd.command_ref = &command{
					name: name,
					path: jset.string_element("path"),
					args: jset.array_string_element("args"),
					env: jset.array_string_element("env"),
					tuple_ref: $<tuple_ref>5,
				}
		cr := cmd.command_ref
		lex.name2cmd[name] = cr
		lex.name2ast[name] = cmd
		cr.tuple_ref = $5
		$$ = define
	  }
	|
	  RUN  NAME
	  {
		lex := yylex.(*yyLexState)
		lex.error("run: unknown command: %s", lex.name)
		return 0

		$$ = nil
	  }
	|
	  FLOW  NAME
	  {
		lex := yylex.(*yyLexState)
		lex.error("flow: unknown command: %s", lex.name)
		return 0

		$$ = nil
	  }
	|
	  //  Note: collapse "run <command>(...)" into single production!
	  RUN  COMMAND_REF  '('  arg_list  ')'  WHEN  expr  {
	  	lex := yylex.(*yyLexState)

		run := lex.run($2, $4, $7)
		if run == nil {
			return 0
		}
		$$ = run
	  }
	|
	  RUN  COMMAND_REF  '('  arg_list  ')'  {
	  	lex := yylex.(*yyLexState)

		run := lex.run($2, $4, nil)
		if run == nil {
			return 0
		}
		$$ = run
	  }
	|
	  FLOW  COMMAND_REF  '('  ')' {
	  	lex := yylex.(*yyLexState)

		flow := lex.flow($2)
		if flow == nil {
			return 0
		}
		$$ = flow
	  }
	|
	  DEFINE  KVCACHE  name
	  {
	  	lex := yylex.(*yyLexState)

		name := $3

		kv := lex.ast(KVCACHE)
		kv.name = name
		lex.name2kv[name] = &kv_cache{
					name: name,
					cache: make(map[string]string),
				}

		define := lex.ast(DEFINE, kv)
		define.name = name

	  	$$ = define
	  }
	|
	  DEFINE  SHARED  KVCACHE  name
	  {
	  	lex := yylex.(*yyLexState)

		name := $4

		kv := lex.ast(KVCACHE)
		kv.name = name
		if lex.name2kv[name] == nil {
			lex.name2kv[name] = &kv_cache{
						name: name,
						cache: make(map[string]string),
					}
		}

		define := lex.ast(DEFINE, kv)
		define.name = name

	  	$$ = define
	  }
	;

kv_store:
	  KV_REF  '$' {
	  	yylex.(*yyLexState).name_is_name = true
	  } name  '('  expr  ','  expr  ')'
	  {
		lex := yylex.(*yyLexState)

		kv_ref := $1
		att := $4
		key := $6
		val := $8

		a := lex.kv_store(kv_ref, att, key, val)
		if a == nil {
			return 0
		}
		$$ = a
	  }
	;

stmt_list:
	  stmt  ';'
	  {
		$$ = yylex.(*yyLexState).ast(STMT_LIST, $1)
	  }
	|
	  stmt_list  stmt  ';'
	  {
		$1.push_left($2)
	  }
	;

arg_list:
	  /*  empty */
	  {
		$$ = nil
	  }
	|
	  expr
	  {
		$$ = yylex.(*yyLexState).ast(ARGV, $1)
	  }
	|
	  arg_list  ','  expr
	  {
		$1.push_left($3)
	  }
	;
%%

var keyword = map[string]int{
	"and":			yy_AND,
	"as":			AS,
	"bool":			yy_BOOL,
	"command":		COMMAND,
	"commands":		COMMANDS,
	"define":		DEFINE,
	"ExpandEnv":		EXPAND_ENV,
	"false":		yy_FALSE,
	"flow":			FLOW,
	"is":			yy_IS,
	"kvcache":		KVCACHE,
	"map":			MAP,
	"not":			NOT,
	"null":			yy_NULL,
	"or":			yy_OR,
	"run":			RUN,
	"set":			yy_SET,
	"shared":		SHARED,
	"string":		yy_STRING,
	"true":			yy_TRUE,
	"tuple":		TUPLE,
	"when":			WHEN,
}

type yyLexState struct {
	in			io.RuneReader	//  source stream
	line_no			uint32	   	//  lexical line number
	eof			bool       	//  seen eof in token stream
	peek			rune       	//  lookahead in lexer
	err			error

	ast_root		*ast
	name			string
	string
	uint64
	array_ref		[]string

	name2ast		map[string]*ast
	name2cmd		map[string]*command
	name2tuple		map[string]*tuple
	name2kv			map[string]*kv_cache
	jset_stack		[]*jset

	command_ref		*command
	tuple_ref		*tuple
	kv_ref			*kv_cache
	name_is_name		bool

	//  map "run <command>(..." ast nodes
	cmd2RUN			map[*command]*ast

	flow_cmd		*command
}

func (lex *yyLexState) pushback(c rune) {

	//  cheap sanity test
	if lex.peek != 0 {
		die("pushback(): push before peek")
	}
	lex.peek = c
	if c == '\n' {
		lex.line_no--
	}
}

// compile a "run <command>(argv) [when qual]"

func (lex *yyLexState) run(cmd *command, argv, when *ast) (run *ast) {

	if lex.flow_cmd == cmd {
		lex.error("command used in flow statement: %s", cmd)
		return nil
	}
	if when != nil && when.is_bool() == false {
		lex.error("run: %s: when clause not bool: %s", cmd, when)
		return nil
	}
	run = lex.ast(RUN, argv, when) 

	if lex.cmd2RUN == nil {
		lex.cmd2RUN = make(map[*command]*ast)
	} else if lex.cmd2RUN[cmd] != nil {
		lex.error("run: %s: command already run", cmd)
		return nil
	}

	lex.cmd2RUN[cmd] = run
	run.command_ref = cmd
	run.name = cmd.name

	return
}

// compile a "flow <command>(argv) [when qual]"

func (lex *yyLexState) flow(cmd *command) (flow *ast) {

	if cmd == lex.flow_cmd {
		lex.error("command already used in flow: %s", cmd)
		return nil
	}
	if lex.cmd2RUN[cmd] != nil {
		lex.error("flow command already uesed in run: %s", cmd)
		return nil
	}
	flow = lex.ast(FLOW)

	lex.flow_cmd = cmd
	flow.command_ref = cmd
	flow.name = cmd.name

	return
}

func (lex *yyLexState) ast(yy_tok int, kids...*ast) *ast {
	parent := &ast{
		yy_tok:		yy_tok,
		line_no:	lex.line_no,
	}
	for i, a := range kids {
		if a == nil {		//  Note: ever nil?
			continue
		}
		if i == 0 {
			parent.push_left(a)
		} else if i == 1 {
			parent.push_right(a)
		} else {
			parent.corrupt("ast: more than two kids")
		}
	}
	return parent
}

/*
 *  Read next UTF8 rune.
 */
func (lex *yyLexState) get() (c rune, eof bool, err error) {

	if lex.eof {
		return 0, true, nil
	}
	if lex.peek != 0 {		/* returned stashed char */
		c = lex.peek
		/*
		 *  Only pushback 1 char.
		 */
		lex.peek = 0
		if c == '\n' {
			lex.line_no++
		}
		return c, false, nil
	}
	c, _, err = lex.in.ReadRune()
	if err != nil {
		if err == io.EOF {
			lex.eof = true
			return 0, true, nil
		}
		return 0, false, err
	}

	if c == unicode.ReplacementChar {
		return 0, false, lex.mkerror("get: invalid unicode sequence")
	}
	if c == '\n' {
		lex.line_no++
	}
	return c, false, nil
}

//  Note: end of file ignored!!

func (lex *yyLexState) lookahead(peek rune, ifyes int, ifno int) (int, error) {
	
	next, eof, err := lex.get()
	if err != nil {
		return 0, err
	}
	if next == peek {
		return ifyes, err
	}
	if !eof {
		lex.pushback(next)
	}
	return ifno, nil
}

/*
 *  Skip '#' comment.
 *  The scan stops on the terminating newline or error
 */
func (lex *yyLexState) skip_comment() (err error) {
	var c rune
	var eof bool

	/*
	 *  Scan for newline, end of file, or error.
	 */
	for c, eof, err = lex.get();  !eof && err == nil;  c, eof, err = lex.get() {
		if c == '\n' {
			return
		}
	}
	return err

}

// skip over whitespace in code, complicated by # coments.

func (lex *yyLexState) skip_space() (c rune, eof bool, err error) {

	for c, eof, err = lex.get();
	    !eof && err == nil;
	    c, eof, err = lex.get() {
		if unicode.IsSpace(c) {
			continue
		}
		if c != '#' {
			return c, false, nil
		}

		/*
		 *  Skipping over # comment terminated by newline or EOF
		 */
		err = lex.skip_comment()
		if err != nil {
			return 0, false, err
		}
	}
	return 0, eof, err
}

/*
 *  Very simple utf8 string scanning, with no proper escapes for characters.
 *
 *  Note:
 *	replace with text.Scanner?
 */
func (lex *yyLexState) scan_string(yylval *yySymType) (eof bool, err error) {
	var c rune
	s := ""

	for c, eof, err = lex.get();
	    !eof && err == nil;
	    c, eof, err = lex.get() {
		if c == '"' {
			yylval.string = s
			return false, nil
		}
		switch c {
		case '\n':
			return false, lex.mkerror("new line in string")
		case '\r':
			return false, lex.mkerror("carriage return in string")
		case '\t':
			return false, lex.mkerror("tab in string")
		case '\\':
			return false, lex.mkerror("backslash in string")
		}
		s += string(c)
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

/*
 *  Scan an almost raw `...`  string as defined in golang.
 *  Carriage return is stripped.
 */
func (lex *yyLexState) scan_raw_string(yylval *yySymType) (eof bool, err error) {
	var c rune
	s := ""

	/*
	 *  Scan a raw string of unicode letters, accepting all but `
	 */
	for c, eof, err = lex.get();
	    !eof && err == nil;
	    c, eof, err = lex.get() {
		
		switch c {
		case '\r':
			//  why does golang skip carriage return in `` strings?
			continue
		case '`':
			yylval.string = s
			return false, nil
		}
		s += string(c)	//  Note: convert to scanner!
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

/*
 *  Scan quoted string that is the same as a raw string but escaped new-line.
 */
func (lex *yyLexState) scan_quote_string(
	yylval *yySymType) (eof bool, err error) {
	var c rune
	s := ""

	/*
	 *  Scan a raw string of unicode letters, accepting all but `
	 */
	for c, eof, err = lex.get();
	    !eof && err == nil;
	    c, eof, err = lex.get() {
		
		switch c {
		case '\r':
			continue
		case '\n':
			//  why does go skip carriage return?  raw is not so raw
			continue
		case '\'':
			yylval.string = s
			return false, nil

		//  backslash rune
		case rune(0x5c):

			//  is next char a quote?
			tok, err := lex.lookahead('\'', '\'', 0)
			if err != nil {
				return false, err
			}
			//  next char not a quote, so abort
			if tok == 0 {
				return false, fmt.Errorf("unknown escape")
			}
			c = rune(tok)
		}
		s += string(c)
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

/*
 *  Scan a word consisting of a sequence of unicode Letters, Numbers and '_'
 *  characters.
 */
func (lex *yyLexState) scan_word(
	yylval *yySymType,
	c rune,
) (tok int, err error) {
	var eof bool

	w := string(c)		//  panic() if cast fails?
	count := 1

	/*
	 *  Scan a string of unicode (?) letters, numbers/digits and '_' 
	 *  characters.
	 */
	for c, eof, err = lex.get();
	    !eof && err == nil;
	    c, eof, err = lex.get() {
		if c > 127 ||
		   (c != '_' &&
		   !unicode.IsLetter(c) &&
		   !unicode.IsNumber(c)) {
			break
		}
		count++
		if count > max_name_rune_count {
			return 0, lex.mkerror("word: too many chars: max=%d",
						max_name_rune_count)
		}
		w += string(c)		//  Note: replace with string builder?
	}
	if err != nil {
		return 0, err
	}
	if !eof {
		lex.pushback(c)		/* first character after word */
	}

	if keyword[w] > 0 {		/* got a keyword */
		return keyword[w], nil	/* return yacc generated token */
	}
	lex.name = w
	yylval.name = w

	if lex.name_is_name {
		return NAME, nil
	}

	//  FLOW_REF
	if lex.flow_cmd != nil && lex.flow_cmd.name == w {
		yylval.command_ref = lex.flow_cmd
		return FLOW_REF, nil
	}

	//  COMMAND REFERENCE IN "define tuple ..."?

	if lex.name2cmd[w] != nil {
		lex.command_ref = lex.name2cmd[w]
		yylval.command_ref = lex.command_ref
		return COMMAND_REF, nil
	}

	//  TUPLE REFERENCE IN "define command ..."

	if lex.name2tuple[w] != nil {
		lex.tuple_ref = lex.name2tuple[w]
		yylval.tuple_ref = lex.tuple_ref
		return TUPLE_REF, nil
	}

	//  SHARED KVCACHE REFEREBCE IN "define shared kvcache <name>"

	if shared_kv[w] != nil {
		lex.kv_ref = shared_kv[w]
		yylval.kv_ref = shared_kv[w]
		return KV_REF, nil
	}

	//  KVCACHE REFEREBCE IN "define kvcache <name>"

	if lex.name2kv[w] != nil {
		lex.kv_ref = lex.name2kv[w]
		yylval.kv_ref = lex.kv_ref
		return KV_REF, nil
	}

	//  AST NODE ?

	if lex.name_is_name == false && lex.name2ast[w] != nil {
		return lex.name2ast[w].yy_tok, nil
	}

	return NAME, nil
}

func (lex *yyLexState) scan_uint64(yylval *yySymType, c rune) (err error) {
	var eof bool

	ui64 := string(c)
	count := 1

	/*
	 *  Scan a string of unicode numbers/digits and let Scanf parse the
	 *  actual digit string.
	 */
	for c, eof, err = lex.get();
	    !eof && err == nil;
	    c, eof, err = lex.get() {
		count++
		if count > 20 {
			return lex.mkerror("uint64 > 20 digits")
		}
		if c > 127 || !unicode.IsNumber(c) {
			break
		}
		ui64 += string(c)
	}
	if err != nil {
		return
	}
	lex.pushback(c)		//  first character after ui64

	yylval.uint64, err = strconv.ParseUint(ui64, 10, 64)
	return
}

func (lex *yyLexState) new_bin_op(tok int, left, right *ast) (a *ast) {

	//  error with left node

	el := func(format string, args...interface{}) *ast {
		lex.line_no = left.line_no
		lex.error(
			yy_name(tok) +
			": left expression: " +
			format,
			args...,
		)
		return nil
	}

	//  error with right node

	er := func(format string, args...interface{}) *ast {
		lex.line_no = right.line_no
		lex.error(
			yy_name(tok) +
			": right expression: " +
			format,
			args...,
		)
		return nil
	}

	switch tok {
	case yy_AND, yy_OR:
		if left.is_bool() == false {
			return el("not bool: %s", left)
		}
		if right.is_bool() == false {
			return er("not bool: %s", right)
		}
	case EQ, NEQ, LT, LTE, GTE, GT:
		can_compare := (left.is_string() && right.is_string()) ||
		               (left.is_uint64() && right.is_uint64()) ||
		               (left.is_bool() && right.is_bool())
		if can_compare == false {
			return el("can not compare: (%s, %s)", left, right)
		}
	case CONCAT, MATCH, NOMATCH:
		if left.is_string() == false {
			return el("not string: %s", left)
		}
		if right.is_string() == false {
			return er("not string: %s", right)
		}
	case MOD, MUL, DIV, ADD, SUB:
		if left.is_uint64() == false {
			return el("not uint64: %s", left)
		}
		if right.is_uint64() == false {
			return er("not uint64: %s", right)
		}
	}

	a = &ast{
		yy_tok:		tok,
		left:		left,
		right:		right,
		line_no:	left.line_no,	//  ought to be op line no
	}
	left.parent = a
	if right != nil {
		right.parent = a
	}
	return a
}

func (lex *yyLexState) new_uni_op(tok int, expr *ast) (a *ast) {

	e := func(format string, args...interface{}) *ast {
		lex.line_no = expr.line_no
		lex.error(yy_name(tok) + ": " + format, args...)
		return nil
	}

	switch tok {
	case NOT:
		if expr.is_bool() == false {
			return e("expression not bool")
		}
	case IS_NULL, IS_NOT_NULL:
	default:
		die("new_uni_op: yy token: %s", yy_name(tok))
	}

	a = &ast{
		yy_tok:		tok,
		left:		expr,
		line_no:	expr.line_no,	//  ought to be op line no
	}
	expr.parent = a
	lex.line_no = expr.line_no
	return
}

//  lexical scan of a token

func (lex *yyLexState) Lex(yylval *yySymType) (tok int) {

	if lex.err != nil {
		return PARSE_ERROR
	}
	if lex.eof {
		return 0
	}
	yylval.name = ""
	c, eof, err := lex.skip_space()
	if err != nil {
		goto LEX_ERROR
	}
	if eof {
		return 0
	}

	switch {

	//  ascii outside of strings, for time being (why?)
	case c > 127:
		err = lex.mkerror("char not ascii: 0x%x", c)
		goto LEX_ERROR

	case c == ':':
		tok, err = lex.lookahead(':', CAST, ':')
		if err != nil {
			goto LEX_ERROR
		}
		return tok
	case c == '=':
		//  clang "==" equality

		tok, err = lex.lookahead('=', EQ, 0)
		if err != nil {
			goto LEX_ERROR
		}
		if tok != 0 {
			return tok
		}

		//  expr regexp operator "=~"

		tok, err = lex.lookahead('~', MATCH, '=')
		if err != nil {
			goto LEX_ERROR
		}
		return tok

	case c == '!':
		//  clang inequality "!="

		tok, err = lex.lookahead('=', NEQ, 0)
		if err != nil {
			goto LEX_ERROR
		}
		if tok != 0 {
			return tok
		}

		//  expr negate match regexp operator "!~"

		tok, err = lex.lookahead('~', NOMATCH, '!')
		if err != nil {
			goto LEX_ERROR
		}
		return tok

	case c == '|':
		tok, err = lex.lookahead('|', CONCAT, '|')
		if err != nil {
			goto LEX_ERROR
		}
		return tok

	case c == '>':
		tok, err = lex.lookahead('=', GTE, GT)
		if err != nil {
			goto LEX_ERROR
		}
		return tok

	case c == '<':

		tok, err = lex.lookahead('=', LTE, LT)
		if err != nil {
			goto LEX_ERROR
		}
		return tok
	case c == '%':
		return MOD
	case c == '/':
		return DIV
	case c == '*':
		return MUL
	case c == '+':
		return ADD
	case c == '-':
		return SUB
	case unicode.IsLetter(c) || c == '_':
		tok, err = lex.scan_word(yylval, c)
		if err != nil {
			goto LEX_ERROR
		}
		return tok

	case unicode.IsNumber(c):
		err = lex.scan_uint64(yylval, c)
		if err != nil {
			goto LEX_ERROR
		}
		return UINT64

	case c == '"':
		lno := lex.line_no	// reset line number on error

		eof, err = lex.scan_string(yylval)
		if err != nil {
			goto LEX_ERROR
		}
		if eof {
			lex.line_no = lno
			err = lex.mkerror("unexpected end of file in string")
			goto LEX_ERROR
		}
		return STRING

	case c == '`':
		lno := lex.line_no	// reset line number on error

		eof, err = lex.scan_raw_string(yylval)
		if err != nil {
			goto LEX_ERROR
		}
		if eof {
			lex.line_no = lno
			err = lex.mkerror("end of file in raw string")
			goto LEX_ERROR
		}
		return STRING
	case c == '\'':
		lno := lex.line_no	// reset line number on error

		eof, err = lex.scan_quote_string(yylval)
		if err != nil {
			goto LEX_ERROR
		}
		if eof {
			lex.line_no = lno
			err = lex.mkerror("end of file in quote string")
			goto LEX_ERROR
		}
		return STRING
	}

	return int(c)

LEX_ERROR:
	lex.err = err
	return PARSE_ERROR
}

func (lex *yyLexState) mkerror(format string, args...interface{}) error {

	msg := fmt.Sprintf(format, args...)
	if lex.line_no == 0 {
		return errors.New(msg)
	}
	return fmt.Errorf("%s, near line %d", msg, lex.line_no)
}

func (lex *yyLexState) error(format string, args...interface{}) {

	lex.Error(fmt.Sprintf(format, args...))
}

func (lex *yyLexState) Error(msg string) {

	if lex.err == nil {			//  only report first error
		lex.err = lex.mkerror("%s", msg)
	}
}

func parse(in io.RuneReader) (*ast, error) {

	lex := &yyLexState{
		in:		in,
		line_no:	1,
		name2ast:	make(map[string]*ast),
		name2cmd:	make(map[string]*command),
		name2tuple:	make(map[string]*tuple),
		name2kv:	make(map[string]*kv_cache),
		ast_root:	&ast{
					yy_tok:		FLOQ,
					line_no:	1,
				},
	}
	yyParse(lex)

	if lex.err != nil {
		return nil, lex.err
	}

	if lex.flow_cmd == nil {
		lex.line_no = 0
		return nil, lex.mkerror("no flow <command> statement")
	}

	return lex.ast_root, lex.err
}

func yy_name(tok int) (name string) {
	//  print token name or int value of yy token
	offset := tok - __MIN_YYTOK + 3
	if (offset < len(yyToknames) && tok > __MIN_YYTOK) {
		name = yyToknames[offset]
	} else {
		name = fmt.Sprintf("UNKNOWN(%d)", tok)
	}
	return
}

func yy_names(toks ...int) (names string) {

       for _, tok := range toks {
               if names == "" {
                       names = yy_name(tok)
               } else {
                       names = names + "," + yy_name(tok)
               }
       }
       return names
}

func yy_name2tok(name string) int {

	for i, nm := range yyToknames {
		if nm == name {
			return i + __MIN_YYTOK - 3
		}
	}
	return __MIN_YYTOK - 2	// == "error" in yyToknames
}

//  project a system attribute like <command>$exit_code

func (lex *yyLexState) project_osx_sys(name string, cmd *command) (*ast) {
	a := &ast{
		name:	name,
		command_ref:	cmd,
		proj_ref:	&projection{
					sysatt_ref: &sysatt{
						name: name,
						command_ref:	cmd,
					},
		},
		line_no:	lex.line_no,
	}
	switch name {
	case "Stdout":
		a.yy_tok = PROJ_OSX_STDOUT
	case "Stderr":
		a.yy_tok = PROJ_OSX_STDERR
	case "exit_code": 
		a.yy_tok = PROJ_OSX_EXIT_CODE
	case "pid":
		a.yy_tok = PROJ_OSX_PID
	case "start_time": 
		a.yy_tok = PROJ_OSX_START_TIME
	case "wall_duration": 
		a.yy_tok = PROJ_OSX_WALL_DURATION
	case "wall_duration_seconds": 
		a.yy_tok = PROJ_OSX_WALL_DURATION_SECONDS

	case "user_sec":
		a.yy_tok = PROJ_OSX_USER_SEC
	case "user_usec":
		a.yy_tok = PROJ_OSX_USER_USEC
	case "user_seconds":
		a.yy_tok = PROJ_OSX_USER_SECONDS

	case "sys_sec":
		a.yy_tok = PROJ_OSX_SYS_SEC
	case "sys_usec":
		a.yy_tok = PROJ_OSX_SYS_USEC
	case "sys_seconds":
		a.yy_tok = PROJ_OSX_SYS_SECONDS
	default:
		lex.error(
			"project_osx_sys: %s: unknown att: %s",
			cmd.name,
			name,
		)
		return nil
	}
	cmd.sref_count++
	a.proj_ref.call_order = cmd.sref_count
	return a
}

func (lex *yyLexState) parse_set(a *ast) bool {

	if jset, err := a.parse_set();  err == nil {
		a.set_ref = jset
	} else {
		format := fmt.Sprintf(
				"parse_set(%s) failed: %%s",
				yy_name(a.yy_tok),
		)
		lex.Error(fmt.Sprintf(format, err))
		return false
	}
	return true
}

func (lex *yyLexState) push_set() {

	lex.jset_stack = append(lex.jset_stack, new_set())
}

func (lex *yyLexState) pop_set() {
	slen := len(lex.jset_stack)
	if slen < 1 {
		panic("slen<1")
	}
	lex.jset_stack = lex.jset_stack[:slen]
}

func (lex *yyLexState) jset() *jset {
	slen := len(lex.jset_stack) - 1

	//  cheap sanity test
	if slen < 0 {
		panic("slen<0")
	}
	return lex.jset_stack[slen]
}

func (lex *yyLexState) add_name_element(name string, ele *ast) (err error) {

	s := lex.jset()

	switch ele.yy_tok {
	case yy_TRUE:
		err = s.add_name_bool(name, true)
	case yy_FALSE:
		err = s.add_name_bool(name, false)
	case UINT64:
		err = s.add_name_uint64(name, ele.uint64)
	case STRING:
		err = s.add_name_string(name, ele.string)
	case yy_SET:
		err = s.add_name_set(name, ele.set_ref)
	case ARRAY:
		err = s.add_name_array(name, ele.array_ref)
	default:
		err = fmt.Errorf("can not add element: %s", yy_name(ele.yy_tok))
	}
	if err != nil {
		lex.error("add_name_element: %s", err)
	}
	return err
}

func (lex *yyLexState) define_command(name string, jset *ast) (cmd *ast) {

	//  Note: ought to be in pass2
	if jset.string_element("path") == "" {
		lex.error("jset has empty or no \"path\" element")
		return nil
	}

	define := lex.ast(DEFINE, lex.ast(COMMAND), jset)

	cmd = define.left
	cmd.name = name
	cmd.command_ref = &command{
				name: name,
				path: jset.string_element("path"),
				args: jset.array_string_element("args"),
				env: jset.array_string_element("env"),
			}
	cf := cmd.command_ref
	lex.name2cmd[name] = cf
	lex.name2ast[name] = cmd

	return define
}

func (lex *yyLexState) define_commands(name_list, jset *ast) *ast {

	//  Note:  move to pass2!

	if jset.string_element("path") == "" {
		lex.error(
			"define commands: " +
			"jset has empty or no \"path\" element",
		)
		return nil
	}

	define := lex.ast(DEFINE)
	jset.parent = define
	define.right = jset

	name_list.yy_tok = COMMANDS
	for an := name_list.left;  an != nil;  an = an.next {
		an = an
		name := an.name
		an.yy_tok = COMMAND
		an.command_ref = &command{
					name: name,
					path: jset.string_element("path"),
					args: jset.array_string_element("args"),
					env: jset.array_string_element("env"),
				}
		cf := an.command_ref
		lex.name2cmd[name] = cf
		lex.name2ast[name] = an
	}
	name_list.yy_tok = COMMANDS
	define.left = name_list
	name_list.parent = define
	jset.parent = define
	return define
}

func (lex *yyLexState) kv_store(
	kv_ref *kv_cache,
	att string,
	key *ast,
	val *ast,
  ) (a *ast) {

	_e := func(format string, args...interface{}) (*ast) {
		format = "kv_store: " + kv_ref.name + ": " + format
		if att == "" {
			lex.error(format, args...)
		} else {
			lex.error(format + ": " +  att, args...)
		}
		return nil
	}

	switch {
	case att != "store":
		a := att
		att = ""
		return _e("unknown $system attribute: %s", a)

	case key.is_string() == false:
		return _e("key expression not string")

	case val.is_string() == false:
		return _e("val expression not string")
	}

	a = &ast{
		yy_tok:		KV_STORE,
		name:		kv_ref.name,
		line_no:        lex.line_no,
		kv_ref:		kv_ref,
	}
	a.push_left(key)
	a.push_right(val)

	return a
}
