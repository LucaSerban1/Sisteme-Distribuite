package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"sync"
)


type MessageType int

const (
	ReadRequest MessageType = iota
	ReadResponse
	WriteRequest
	ForwardWrite
	Update
	Ack
	WriteDone
)

type Message struct {
	Tip         MessageType
	SenderID    int
	InitiatorID int
	Valoare     int
}


const IDNodPrincipal = 0

type Nod struct {
	id            int
	valoareLocala int
	inbox         chan Message
	noduri        []*Nod
	client        chan Message
}

func NewNod(id, n int, client chan Message) *Nod {
	return &Nod{
		id:     id,
		inbox:  make(chan Message, n),
		client: client,
	}
}

func (nod *Nod) setNoduri(noduri []*Nod) {
	nod.noduri = noduri
}

func (nod *Nod) esteNodPrincipal() bool {
	return nod.id == IDNodPrincipal
}

func (nod *Nod) nodPrincipal() *Nod {
	return nod.noduri[IDNodPrincipal]
}

func (nod *Nod) sendMessage(dest chan Message, msg Message) {
	msg.SenderID = nod.id
	dest <- msg
}

func (nod *Nod) ruleaza() {
	for msg := range nod.inbox {
		switch msg.Tip {
		case ReadRequest:
			nod.handleReadRequest()
		case WriteRequest:
			nod.handleWriteRequest(msg)
		case ForwardWrite:
			nod.handleForwardWrite(msg)
		case Update:
			nod.handleUpdate(msg)
		case WriteDone:
			nod.handleWriteDone()
		default:
			panic(fmt.Sprintf("nodul %d: mesaj neasteptat %v", nod.id, msg.Tip))
		}
	}
}

func (nod *Nod) handleReadRequest() {
	nod.sendMessage(nod.client, Message{Tip: ReadResponse, Valoare: nod.valoareLocala})
}

func (nod *Nod) handleWriteRequest(msg Message) {
	if nod.esteNodPrincipal() {
		nod.executaScriere(nod.id, msg.Valoare)
		return
	}

	nod.sendMessage(nod.nodPrincipal().inbox, Message{
		Tip:         ForwardWrite,
		InitiatorID: nod.id,
		Valoare:     msg.Valoare,
	})
}

func (nod *Nod) handleForwardWrite(msg Message) {
	nod.executaScriere(msg.InitiatorID, msg.Valoare)
}

func (nod *Nod) executaScriere(initiatorID, valoare int) {
	nod.valoareLocala = valoare
	nod.trimiteUpdateLaBackup(valoare)
	nod.asteaptaAckuri()
	nod.confirmaScriere(initiatorID)
}

func (nod *Nod) trimiteUpdateLaBackup(valoare int) {
	for _, backup := range nod.noduri {
		if backup.id == nod.id {
			continue
		}
		nod.sendMessage(backup.inbox, Message{Tip: Update, Valoare: valoare})
	}
}

func (nod *Nod) asteaptaAckuri() {
	nrBackupuri := len(nod.noduri) - 1
	for range nrBackupuri {
		msg := <-nod.inbox
		if msg.Tip != Ack {
			panic(fmt.Sprintf("nodul principal: asteptam ACK, am primit %v", msg.Tip))
		}
	}
}

func (nod *Nod) confirmaScriere(initiatorID int) {
	if initiatorID == nod.id {
		nod.sendMessage(nod.client, Message{Tip: WriteDone})
		return
	}
	nod.sendMessage(nod.noduri[initiatorID].inbox, Message{Tip: WriteDone})
}

func (nod *Nod) handleUpdate(msg Message) {
	nod.valoareLocala = msg.Valoare
	nod.sendMessage(nod.nodPrincipal().inbox, Message{Tip: Ack})
}

func (nod *Nod) handleWriteDone() {
	nod.sendMessage(nod.client, Message{Tip: WriteDone})
}


type Client struct {
	inbox  chan Message
	noduri []*Nod
}

func NewClient(inbox chan Message, noduri []*Nod) *Client {
	return &Client{inbox: inbox, noduri: noduri}
}

func (c *Client) Citeste(id int) int {
	c.noduri[id].inbox <- Message{Tip: ReadRequest}
	raspuns := c.asteaptaRaspuns(ReadResponse)
	return raspuns.Valoare
}

func (c *Client) Scrie(id, valoare int) {
	c.noduri[id].inbox <- Message{Tip: WriteRequest, Valoare: valoare}
	c.asteaptaRaspuns(WriteDone)
}

func (c *Client) asteaptaRaspuns(tipAsteptat MessageType) Message {
	msg := <-c.inbox
	if msg.Tip != tipAsteptat {
		panic("client: raspuns neasteptat")
	}
	return msg
}


type Operatie struct {
	Tip     string
	NodID   int
	Valoare int
}

func citireInput() (int, []Operatie) {
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Split(bufio.ScanWords)

	n := citesteInt(scanner)
	m := citesteInt(scanner)

	operatii := make([]Operatie, m)
	for i := range operatii {
		operatii[i] = citesteOperatie(scanner)
	}

	return n, operatii
}

func citesteOperatie(scanner *bufio.Scanner) Operatie {
	op := Operatie{Tip: citesteCuvant(scanner)}
	op.NodID = citesteInt(scanner)
	if op.Tip == "W" {
		op.Valoare = citesteInt(scanner)
	}
	return op
}

func citesteCuvant(scanner *bufio.Scanner) string {
	if !scanner.Scan() {
		panic("input incomplet")
	}
	return scanner.Text()
}

func citesteInt(scanner *bufio.Scanner) int {
	val, err := strconv.Atoi(citesteCuvant(scanner))
	if err != nil {
		panic(err)
	}
	return val
}


func creeazaRetea(n int, client chan Message) []*Nod {
	noduri := make([]*Nod, n)
	for i := range noduri {
		noduri[i] = NewNod(i, n, client)
	}
	for _, nod := range noduri {
		nod.setNoduri(noduri)
	}
	return noduri
}

func pornesteNoduri(noduri []*Nod, wg *sync.WaitGroup) {
	for _, nod := range noduri {
		wg.Go(nod.ruleaza)
	}
}

func opresteNoduri(noduri []*Nod, wg *sync.WaitGroup) {
	for _, nod := range noduri {
		close(nod.inbox)
	}
	wg.Wait()
}

func executaOperatii(client *Client, operatii []Operatie) {
	for _, op := range operatii {
		switch op.Tip {
		case "R":
			fmt.Println(client.Citeste(op.NodID))
		case "W":
			client.Scrie(op.NodID, op.Valoare)
		default:
			panic("operatie necunoscuta: " + op.Tip)
		}
	}
}

func main() {
	n, operatii := citireInput()

	canalClient := make(chan Message, n)
	noduri := creeazaRetea(n, canalClient)
	client := NewClient(canalClient, noduri)

	var wg sync.WaitGroup
	pornesteNoduri(noduri, &wg)

	executaOperatii(client, operatii)

	opresteNoduri(noduri, &wg)
}