//  topological sort of arc pairs, using the kahn algorithm
//
//	https://en.wikipedia.org/wiki/Topological_sorting#Kahn.27s_algorithm
//
//  the graph is a list of arc pairs.  the two nodes in the arc are separated by
//  a single space character.
//
//  Note:
//	tsort needs to use the rel2_strXstr data type!  currently rel2_strXstr''//	only used in pass2.go
//
//	upon failure, need to return an example cycle, to aid debuging.

package main

import (
	"errors"
	"fmt"
	"strings"
)

func tsort(arc []string) (order []string) {

	edge := make(map[string][]string)
	node := make(map[string]bool)
	inbound := make(map[string]uint64)
	root := make(map[string]bool)

	//  build the node{}, edge{}, and inbound{} maps of graph

	for _, e := range arc {

		pair := strings.Split(e, "\t")

		source := pair[0]
		target := pair[1]
		if source == target {
			return nil
		}

		node[source] = true
		node[target] = true
		if source != target {
			edge[source] = append(edge[source], target)
			inbound[target]++
		}
	}

	//  build the root{} map

	for n := range node {
		if inbound[n] == 0 {
			root[n] = true
		}
	}

	visited := 0
	order = make([]string, 0)

	//  while the root set has elements
	//	select any root element, say r1
	//	delete r1 from root set
	//	add r1 to order list
	//	increment count of visited nodes
	//	visit each target, say tN, of r1
	//		decrement tN inbound node count
	//		add tN to root set if inbound count <= 0
	//  ordered if visited count == node count

	for len(root) > 0 {
		var r1 string

		for r1 = range root {
			break
		}
		delete(root, r1)

		order = append(order, r1)
		visited++

		//  have any of the nodes that r1 points to themselves become
		//  roots?  if so, then add them to the root set

		for _, tN := range edge[r1] {
			inbound[tN]--
			if inbound[tN] <= 0 {
				root[tN] = true
			}
		}
	}
	if visited == len(node) {
		return order
	}
	return nil
}

type rel2_strXstr map[string]map[string]bool

func (r2 rel2_strXstr) add(a, b string) error {

	switch {
	case a == "":
		return errors.New("element a string is empty")
	case b == "":
		return errors.New("element b string is empty")
	case strings.ContainsRune(a, '\t'):
		return errors.New("element in \"a\" contains tab")
	case strings.ContainsRune(a, '\n'):
		return errors.New("element in \"a\" contains newline")
	case strings.ContainsRune(b, '\t'):
		return errors.New("element in \"b\" contains tab")
	case strings.ContainsRune(b, '\n'):
		return errors.New("element in \"b\" contains newline")
	}

	if r2[a] == nil {
		r2[a] = make(map[string]bool)
	}
	r2[a][b] = true

	return nil
}

func (r2 rel2_strXstr) delete(a, b string) {
	
	delete(r2[a], b)
	if len(r2[a]) == 0 {	//  Note: delete does not free map bound to a
		r2[a] = nil
	}
}

func (r2 rel2_strXstr) String() string {
	var sb strings.Builder

	for ele1, proj2 := range r2 {
		for ele2, ok := range proj2 {
			if ok || true {
				sb.WriteString(ele1)
				sb.WriteString("\t")
				sb.WriteString(ele2)
				sb.WriteString("\n")
			}
		}
	}
	return sb.String()
}

func (r2 rel2_strXstr) reaches(a, b string) bool {

	visited := make(map[string]bool)

	var walk func(string, string) bool

	walk = func(at string, tgt string) bool  {

		if at == tgt {
			return true
		}

		adj := r2[at]

		if visited[at] == false {
			for to, _ := range adj {
				if walk(to, tgt) {
					return true
				}
			}

		}
		visited[at] = true
		return false
	}

	return walk(a, b)
}

func (r2 rel2_strXstr) is_dag() bool {

	arcs := make([]string, 0)
	for ele1, proj2 := range r2 {
		for ele2, ok := range proj2 {
			if ok {
				arc := fmt.Sprintf("%s\t%s", ele1, ele2)
				arcs = append(arcs, arc)
			}
		}
	}
	return tsort(arcs) != nil
}
