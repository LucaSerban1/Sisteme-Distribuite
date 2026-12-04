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
	TransferRequest
	TransferResponse
	NewPrimary
	WriteDone
	SyncRequest
	Update
	Ack
	SyncDone
)

type Message struct {
	Tip      MessageType
	SenderID int
	Valoare  int
}


const IDNodPrincipalInitial = 0

type Nod struct {
	id             int
	valoareLocala  int
	idNodPrincipal int
	inbox          chan Message
	noduri         []*Nod
	client         chan Message
}

func NewNod(id, n int, client chan Message) *Nod {
	return &Nod{
		id:             id,
		idNodPrincipal: IDNodPrincipalInitial,
		inbox:          make(chan Message, n),
		client:         client,
	}
}

func (nod *Nod) setNoduri(noduri []*Nod) {
	nod.noduri = noduri
}

func (nod *Nod) esteNodPrincipal() bool {
	return nod.id == nod.idNodPrincipal
}

func (nod *Nod) sendMessage(dest chan Message, msg Message) {
	msg.SenderID = nod.id
	dest <- msg
}

func (nod *Nod) trimiteLaNod(idDest int, msg Message) {
	nod.sendMessage(nod.noduri[idDest].inbox, msg)
}

func (nod *Nod) trimiteLaClient(msg Message) {
	nod.sendMessage(nod.client, msg)
}

func (nod *Nod) trimiteLaCeilalti(msg Message) {
	for _, dest := range nod.noduri {
		if dest.id != nod.id {
			nod.trimiteLaNod(dest.id, msg)
		}
	}
}

func (nod *Nod) asteaptaMesaj(tipAsteptat MessageType) Message {
	msg := <-nod.inbox
	if msg.Tip != tipAsteptat {
		panic(fmt.Sprintf("nodul %d: asteptam %v, am primit %v", nod.id, tipAsteptat, msg.Tip))
	}
	return msg
}

func (nod *Nod) ruleaza() {
	for msg := range nod.inbox {
		switch msg.Tip {
		case ReadRequest:
			nod.handleReadRequest()
		case WriteRequest:
			nod.handleWriteRequest(msg)
		case TransferRequest:
			nod.handleTransferRequest(msg)
		case NewPrimary:
			nod.handleNewPrimary(msg)
		case SyncRequest:
			nod.handleSyncRequest()
		case Update:
			nod.handleUpdate(msg)
		default:
			panic(fmt.Sprintf("nodul %d: mesaj neasteptat %v", nod.id, msg.Tip))
		}
	}
}

func (nod *Nod) handleReadRequest() {
	nod.trimiteLaClient(Message{Tip: ReadResponse, Valoare: nod.valoareLocala})
}

func (nod *Nod) handleWriteRequest(msg Message) {
	if !nod.esteNodPrincipal() {
		nod.preiaRolulDePrincipal()
	}

	nod.valoareLocala = msg.Valoare
	nod.trimiteLaClient(Message{Tip: WriteDone})
}

func (nod *Nod) preiaRolulDePrincipal() {
	nod.trimiteLaNod(nod.idNodPrincipal, Message{Tip: TransferRequest})
	raspuns := nod.asteaptaMesaj(TransferResponse)

	nod.valoareLocala = raspuns.Valoare
	nod.idNodPrincipal = nod.id
	nod.trimiteLaCeilalti(Message{Tip: NewPrimary})
}

func (nod *Nod) handleTransferRequest(msg Message) {
	nod.trimiteLaNod(msg.SenderID, Message{Tip: TransferResponse, Valoare: nod.valoareLocala})
	nod.idNodPrincipal = msg.SenderID
}

func (nod *Nod) handleNewPrimary(msg Message) {
	nod.idNodPrincipal = msg.SenderID
}

func (nod *Nod) handleSyncRequest() {
	if !nod.esteNodPrincipal() {
		nod.trimiteLaNod(nod.idNodPrincipal, Message{Tip: SyncRequest})
		return
	}

	nod.trimiteLaCeilalti(Message{Tip: Update, Valoare: nod.valoareLocala})
	nod.asteaptaAckuri()
	nod.trimiteLaClient(Message{Tip: SyncDone})
}

func (nod *Nod) asteaptaAckuri() {
	nrBackupuri := len(nod.noduri) - 1
	for range nrBackupuri {
		nod.asteaptaMesaj(Ack)
	}
}

func (nod *Nod) handleUpdate(msg Message) {
	nod.valoareLocala = msg.Valoare
	nod.trimiteLaNod(msg.SenderID, Message{Tip: Ack})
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

func (c *Client) Sincronizeaza() {
	c.noduri[IDNodPrincipalInitial].inbox <- Message{Tip: SyncRequest}
	c.asteaptaRaspuns(SyncDone)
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

	switch op.Tip {
	case "R":
		op.NodID = citesteInt(scanner)
	case "W":
		op.NodID = citesteInt(scanner)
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
		case "SYNC":
			client.Sincronizeaza()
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
