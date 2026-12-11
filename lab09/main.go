package main

import (
	"bufio"
	"fmt"
	"os"
	"slices"
	"strconv"
	"sync"
)


type MessageType int

const (
	OperatieLocala MessageType = iota
	Citire
	Sincronizare
	TrimiteOperatie
	OperatieServer
	Ack
	Gata
	Raspuns
)

type Message struct {
	Tip      MessageType
	SenderID int
	Op       Operatie
	Document string
}


type OpType int

const (
	Ins OpType = iota
	Del
	Noop
)

type Operatie struct {
	Tip      OpType
	Pos      int
	Char     rune
	ClientID int
}

func IT(o1, o2 Operatie) Operatie {
	switch {
	case o1.Tip == Noop || o2.Tip == Noop:
		return o1
	case o1.Tip == Ins && o2.Tip == Ins:
		return itInsIns(o1, o2)
	case o1.Tip == Ins && o2.Tip == Del:
		return itInsDel(o1, o2)
	case o1.Tip == Del && o2.Tip == Ins:
		return itDelIns(o1, o2)
	default:
		return itDelDel(o1, o2)
	}
}

func itInsIns(o1, o2 Operatie) Operatie {
	if o2.Pos < o1.Pos || (o2.Pos == o1.Pos && o2.ClientID < o1.ClientID) {
		o1.Pos++
	}
	return o1
}

func itInsDel(o1, o2 Operatie) Operatie {
	if o2.Pos < o1.Pos {
		o1.Pos--
	}
	return o1
}

func itDelIns(o1, o2 Operatie) Operatie {
	if o2.Pos <= o1.Pos {
		o1.Pos++
	}
	return o1
}

func itDelDel(o1, o2 Operatie) Operatie {
	if o2.Pos < o1.Pos {
		o1.Pos--
	} else if o2.Pos == o1.Pos {
		return Operatie{Tip: Noop, ClientID: o1.ClientID}
	}
	return o1
}

func aplica(doc []rune, op Operatie) []rune {
	switch op.Tip {
	case Ins:
		return slices.Insert(doc, op.Pos, op.Char)
	case Del:
		return slices.Delete(doc, op.Pos, op.Pos+1)
	default:
		return doc
	}
}


type Server struct {
	document []rune
	inbox    chan Message
	clienti  []*Client
}

func NewServer(n int) *Server {
	return &Server{inbox: make(chan Message, n)}
}

func (s *Server) setClienti(clienti []*Client) {
	s.clienti = clienti
}

func (s *Server) ruleaza() {
	for msg := range s.inbox {
		switch msg.Tip {
		case TrimiteOperatie:
			s.handleTrimiteOperatie(msg)
		}
	}
}

func (s *Server) handleTrimiteOperatie(msg Message) {
	s.document = aplica(s.document, msg.Op)
	s.retransmite(msg.SenderID, msg.Op)
	s.asteaptaAckuri()
	s.clienti[msg.SenderID].inbox <- Message{Tip: Gata}
}

func (s *Server) retransmite(senderID int, op Operatie) {
	for _, client := range s.clienti {
		if client.id == senderID {
			continue
		}
		client.inbox <- Message{Tip: OperatieServer, Op: op}
	}
}

func (s *Server) asteaptaAckuri() {
	for range len(s.clienti) - 1 {
		msg := <-s.inbox
		if msg.Tip != Ack {
			fmt.Printf("server: asteptam Ack, am primit %v", msg.Tip)
		}
	}
}

type Client struct {
	id         int
	document   []rune
	buffer     []Operatie
	inbox      chan Message
	server     *Server
	raspunsuri chan Message
}

func NewClient(id int, server *Server, raspunsuri chan Message) *Client {
	return &Client{
		id:         id,
		inbox:      make(chan Message, 1),
		server:     server,
		raspunsuri: raspunsuri,
	}
}

func (c *Client) sendMessage(dest chan Message, msg Message) {
	msg.SenderID = c.id
	dest <- msg
}

func (c *Client) ruleaza() {
	for msg := range c.inbox {
		switch msg.Tip {
		case OperatieLocala:
			c.handleOperatieLocala(msg.Op)
		case Citire:
			c.handleCitire()
		case Sincronizare:
			c.handleSincronizare()
		case OperatieServer:
			c.handleOperatieServer(msg.Op)
		}
	}
}

func (c *Client) handleOperatieLocala(op Operatie) {
	op.ClientID = c.id
	c.document = aplica(c.document, op)
	c.buffer = append(c.buffer, op)
	c.sendMessage(c.raspunsuri, Message{Tip: Gata})
}

func (c *Client) handleCitire() {
	c.sendMessage(c.raspunsuri, Message{Tip: Raspuns, Document: string(c.document)})
}

func (c *Client) handleSincronizare() {
	for _, op := range c.buffer {
		c.sendMessage(c.server.inbox, Message{Tip: TrimiteOperatie, Op: op})
		c.asteaptaConfirmare()
	}
	c.buffer = nil
	c.sendMessage(c.raspunsuri, Message{Tip: Gata})
}

func (c *Client) asteaptaConfirmare() {
	msg := <-c.inbox
	if msg.Tip != Gata {
		fmt.Printf("clientul %d: asteptam Gata, am primit %v", c.id, msg.Tip)
	}
}

func (c *Client) handleOperatieServer(s Operatie) {
	bufferNou := make([]Operatie, 0, len(c.buffer))
	for _, l := range c.buffer {
		bufferNou = append(bufferNou, IT(l, s))
		s = IT(s, l)
	}
	c.buffer = bufferNou
	c.document = aplica(c.document, s)
	c.sendMessage(c.server.inbox, Message{Tip: Ack})
}

type Comanda struct {
	Tip      string
	ClientID int
	Pos      int
	Char     rune
}

func citireInput() (int, []Comanda) {
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Split(bufio.ScanWords)

	n := citesteInt(scanner)
	m := citesteInt(scanner)

	comenzi := make([]Comanda, m)
	for i := range comenzi {
		comenzi[i] = citesteComanda(scanner)
	}

	return n, comenzi
}

func citesteComanda(scanner *bufio.Scanner) Comanda {
	cmd := Comanda{Tip: citesteCuvant(scanner)}
	switch cmd.Tip {
	case "INS":
		cmd.ClientID = citesteInt(scanner)
		cmd.Pos = citesteInt(scanner)
		cmd.Char = []rune(citesteCuvant(scanner))[0]
	case "DEL":
		cmd.ClientID = citesteInt(scanner)
		cmd.Pos = citesteInt(scanner)
	case "READ":
		cmd.ClientID = citesteInt(scanner)
	case "SYNC":
	}
	return cmd
}

func citesteCuvant(scanner *bufio.Scanner) string {
	if !scanner.Scan() {
		fmt.Println("input incomplet")
	}
	return scanner.Text()
}

func citesteInt(scanner *bufio.Scanner) int {
	val, err := strconv.Atoi(citesteCuvant(scanner))
	if err != nil {
		fmt.Println(err)
	}
	return val
}

func creeazaRetea(n int, raspunsuri chan Message) (*Server, []*Client) {
	server := NewServer(n)
	clienti := make([]*Client, n)
	for i := range clienti {
		clienti[i] = NewClient(i, server, raspunsuri)
	}
	server.setClienti(clienti)
	return server, clienti
}

func pornesteNoduri(server *Server, clienti []*Client, wg *sync.WaitGroup) {
	wg.Go(server.ruleaza)
	for _, client := range clienti {
		wg.Go(client.ruleaza)
	}
}

func opresteNoduri(server *Server, clienti []*Client, wg *sync.WaitGroup) {
	close(server.inbox)
	for _, client := range clienti {
		close(client.inbox)
	}
	wg.Wait()
}

func cere(client *Client, raspunsuri chan Message, msg Message) Message {
	client.inbox <- msg
	return <-raspunsuri
}

func executaComenzi(clienti []*Client, raspunsuri chan Message, comenzi []Comanda) {
	for _, cmd := range comenzi {
		switch cmd.Tip {
		case "INS":
			op := Operatie{Tip: Ins, Pos: cmd.Pos, Char: cmd.Char}
			cere(clienti[cmd.ClientID], raspunsuri, Message{Tip: OperatieLocala, Op: op})
		case "DEL":
			op := Operatie{Tip: Del, Pos: cmd.Pos}
			cere(clienti[cmd.ClientID], raspunsuri, Message{Tip: OperatieLocala, Op: op})
		case "READ":
			raspuns := cere(clienti[cmd.ClientID], raspunsuri, Message{Tip: Citire})
			fmt.Printf("\"%s\"\n", raspuns.Document)
		case "SYNC":
			for _, client := range clienti {
				cere(client, raspunsuri, Message{Tip: Sincronizare})
			}
		}
	}
}

func main() {
	n, comenzi := citireInput()

	raspunsuri := make(chan Message, 1)
	server, clienti := creeazaRetea(n, raspunsuri)

	var wg sync.WaitGroup
	pornesteNoduri(server, clienti, &wg)

	executaComenzi(clienti, raspunsuri, comenzi)

	opresteNoduri(server, clienti, &wg)
}