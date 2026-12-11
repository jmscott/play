package main

func server(root *ast) {

	for i := uint16(0);  i < floq_flows;  i++ {

		flo := compile(root)

		//  wake up the flock

		close(flo.compiling)
	}

	select{}
}
