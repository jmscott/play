package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type flow struct {

	//  flow sequence, driven by "flow <command>()"

	seq		uint64

	//  synchronize all "op" goroutines in this flow

	wg_op		sync.WaitGroup

	//  total number of go routine "operators" per compiled flow.
	//  sets the operator WaitGroup().
	//  no need for atomic, since only synchronous compile() changes.

	op_count	uint16

	//  the next flow, fetched by each op goroutine

	next_flow	*flow
	next_mux	sync.Mutex
	compiling	chan(bool)
}

//  a river to my people ...

type flow_chan chan *flow

var new_flow_mux	sync.Mutex
var next_flow_seq	chan(uint64)

func (flo *flow) new() *flow {

	new_flow_mux.Lock()

	//
	//  make channel for new floq sequences.
	//
	//  Note: why not move to init()!

	if next_flow_seq == nil {
		next_flow_seq = make(chan(uint64))
		seq := uint64(1)
		go func() {
			for {
				next_flow_seq <- seq
				seq++
			}
		}()
	}
	new_flow_mux.Unlock()

	seq := <- next_flow_seq

	//  the first flow starts with op_count 0 and incremented by compile().
	//  subsequent flows use op count of previous flows.  a flow is done
	//  when all its opcodes finish.

	op_count := uint16(0)

	//  op count is static after compilation

	if flo != nil {
		op_count = flo.op_count
	}

	f := &flow{
		seq:		seq,
		op_count:	op_count,
		compiling:	make(chan(bool)),
	}

	var wg sync.WaitGroup
	wg.Add(int(op_count))
	f.wg_op = wg

	return f
}

//   increment operator count for a flow operation by +1

func (flo *flow) incr() {
	flo.wg_op.Add(1)

	//  Note: no test of overflow for uint16!
	flo.op_count++
}

//   decrement operator count for a flow operation by -1

func (flo *flow) decr() {
	flo.wg_op.Add(-1)

	if flo.op_count == 0 {
		freak("op_count == 0")
	}
	flo.op_count--
}

//  start an os process as part of the "flow <command>" statement

type osx_start struct {

	*command
	cx		*command	//  executiung version of command

	stdin		io.WriteCloser
	stdout		*bufio.Reader
	stderr		bytes.Buffer

	process		*os.Process
}

func (flo *flow) next() *flow {

	var nm string

	if floq_trace_next_op {
		nm = fmt.Sprintf("%s#%d", rcaller(2), flo.seq)

		trace("%s: entered", nm)
	}

	flo.wg_op.Done()

	//  wait for all operators in this flow to finish

	flo.wg_op.Wait()

	//  allocate a new flow ... only once.

	flo.next_mux.Lock()
	defer func() {
		flo.next_mux.Unlock()
	}()
	
	if flo.next_flow == nil {
		flo.next_flow = flo.new()
	}

	if floq_trace_next_op {
		trace("next flow: %d", flo.next_flow.seq)
	}

	return flo.next_flow
}

func (flo *flow) String() string {

	if flo == nil {
		return "(*flow)(nil)"
	}
	return fmt.Sprintf("flow#%d", flo.seq)
}

//  start a process that runs perpetually.
//  fatal error if process exits.

func (flo *flow) start(cmd *command) (pro *osx_start) {

	var err error

	pro = &osx_start{
		command:	cmd,
	}

	//  executing version of static command
	cx := exec.Command(cmd.look_path)
	name := cmd.name

	cx.Path = cmd.look_path
	cx.Args = cmd.args
	cx.Env = cmd.env

	pro.stdin, err = cx.StdinPipe()
	if err != nil {
		die("cmd.StdinPipe(%s) failed: %s", name, err)
	}

	var r io.ReadCloser

	r, err = cx.StdoutPipe()
	if err != nil {
		die("cmd.StdoutPipe(%s) failed: %s", name, err)
	}
	pro.stdout = bufio.NewReader(r)

	cx.Stderr = &pro.stderr

	err = cx.Start()
	if err != nil {
		die("cmd.Start(%s) failed: %s", name, err)
	}
	pro.process = cx.Process

	//  Wait() on a process that should never terminate

	go func() {
		err := cx.Wait()

		//  floq process exiting due to user signal
		//
		//  Note:
		//	causes a race when -race compiled into floq exectutable.
		if caught_sig != nil {
			return
		}

		if err != nil {
			die("Wait(%s) failed: %s", cmd, err)
		}

		//  pause to allow another go routine to handle error
		//  Note:  deep and ugly hack!  Need to fix.
		time.Sleep(time.Second)

		die("unexpected return Wait(%s): no error", cmd)
	}()

	return pro
}

//  start the comand of a "flow <command>();" statement and perptually feed
//  lines of strings downstream

func (flo *flow) osx_flow(cmd *command) (out string_chan) {

	out = make(string_chan)

	go func() {

		<-flo.compiling

		pro := flo.start(cmd)

		stdout := pro.stdout

		for {
			str, err := stdout.ReadString('\n')
			if err != nil {

				os.Stderr.WriteString(
					"ERROR: command failed: " +
					cmd.name + "\n" +
					pro.stderr.String() + "\n",
				)
				os.Stderr.Write(pro.stderr.Bytes())

				//  unfortunalty we can not capture Stderr
				//  since Wait() closed both std{out,err} upon
				//  exit of processes.
				//
				//  the fix is to write our own version of 
				//  exec/wait/pipes, one fine day

				if err == io.EOF {
					die("%s: unexpected EOF", cmd)
				}
				if errors.Is(err, os.ErrClosed) {
					die("%s: unexpected stdin closed", cmd)
				}
				die("%s: Read(stdout) failed: %s", cmd, err)
			}

			out <- string_value{
				string:		str,
			}
		}
	}()
	return out
}

//  project the sequence number of current flow

func (flo *flow) proj_seq(in string_chan) (out uint64_chan) {

	out = make(uint64_chan)

	go func() {

		<-flo.compiling

		for {
			<- in		//  only send if flow record

			out <- uint64_value{
				uint64:		flo.seq,
			}

			flo = flo.next()
		}
	}()

	return
}

//  project the tab separated field associated with a particular attribute

func (flo *flow) proj_flow_tsv_att(
	proj *projection,
	in string_chan,
  ) (out string_chan) {

	out = make(string_chan)

	go func() {

		<-flo.compiling

		idx := proj.att_ref.tab_field-1

		for {
			sv := <-in

			if sv.is_null == false {
				fld := strings.Split(sv.string, "\t")
				if int(idx) >= len(fld) {
					die(
						"flow#%d: " +
						"index >= field " +
						"count: %d >= %d: %s: %s",
						flo.seq,
						int(idx),
						len(fld),
						proj,
						sv.string) 

				}

				sv.string = fld[idx]
			}
			out <- sv

			flo = flo.next()
		}
	}()
	return
}

func (flo *flow) offbeat(name string) {
	freak("flow out of sync: value seen twice: " + name + " != nil")
}
