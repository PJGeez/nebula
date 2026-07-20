## Project Blueprint: "Project Nebula"
System Nature: Distributed, Multi-User, Real-Time Transactional Database Engine
Language Stack: Pure Go (Go Standard Library Only: os, net, sync, syscall, encoding/binary)
Core Architecture: MVCC (Multi-Version Concurrency Control) Storage Engine + TCP Binary Multiplexer + Pub/Sub Delta Engine
------------------------------
## PART 1: The Software Development Life Cycle (SDLC)
This project must follow a strict Iterative, Bottom-Up V-Model. Because database layers depend heavily on the hardware/disk abstraction beneath them, you cannot build upper layers (like network streaming) safely without verifying the data integrity of lower layers (storage engine) first.

[Phase 4: Network & Pub/Sub] ---------> [Integration Testing]
   [Phase 3: MVCC & Engine] ----------> [Concurrency Stress Testing]
      [Phase 2: B+Tree Index] --------> [Data Corruption Mocking]
         [Phase 1: Disk Layout] ------> [ACID & Crash Recovery Verification]

## Phase 1: Disk I/O & Slotted-Page Storage (Weeks 1–4)

* Objective: Establish the binary format on disk and bypass the OS cache layer.
* AI Agent Prompt Strategy: Give the agent strict instructions to handle raw bytes. Do not allow it to use JSON, Gob, or CSV string encoding. Everything must be fixed-width or slotted byte offsets.
* Gate Exit Condition: The system must survive a simulated sudden process kill (os.Exit(1)) mid-write without losing previously committed data pages.

## Phase 2: Indexing & In-Memory Buffer Pool (Weeks 5–8)

* Objective: Eliminate full-table scans and prevent out-of-memory (OOM) crashes by manually swapping memory pages to disk.
* AI Agent Prompt Strategy: Force the agent to write a deterministic Cache Replacement Policy (LRU or Clock algorithm) using raw arrays, avoiding Go’s map allocations to dodge the Garbage Collector.
* Gate Exit Condition: Zero memory allocations (0 allocs/op via Go benchmarks) during steady-state read/write index lookups.

## Phase 3: Transaction Management & MVCC Engine (Weeks 9–12)

* Objective: Support multi-user concurrency without using global thread locks.
* AI Agent Prompt Strategy: Instruct the agent to build an isolated Transaction Manager that appends monotonically increasing transaction IDs (TxID) to every row tuple.
* Gate Exit Condition: 100 concurrent goroutines executing random updates on intersecting rows must yield a strictly serializable state with no race conditions detected via go test -race.

## Phase 4: Network Server & Real-Time Pub/Sub Broadcast (Weeks 13–16)

* Objective: Expose the engine over TCP and implement non-blocking event streaming to multi-user clients.
* AI Agent Prompt Strategy: Guide the agent to implement a binary framing protocol (Length-Prefix framing) over TCP, hooked directly to a Go channel multiplexer.
* Gate Exit Condition: A mutation from User A propagates a structured delta payload to User B's network socket within < 5ms under load.

------------------------------
## PART 2: Comprehensive Architecture Design & Documentation
Use this exact technical specification section as the core prompt context for your coding agents.
## 1. Storage & Page Engine Specification
The database stores all information inside a single file split into independent blocks called Pages. Every page is exactly 4096 bytes (4KB) to align perfectly with SSD hardware block boundaries.
## Page Binary Layout (Slotted-Page Architecture)

+-----------------------------------------------------------------------+

| PAGE HEADER (24B) | SLOT ARRAY (Offset, Length) | Free Space |  DATA  |
+-----------------------------------------------------------------------+

|<- Fixed Front --->|<- Grows Forward ----------->|            |<--Back-|

## Header Struct Definition (24 Bytes Fixed)

* PageLSN (uint64): Log Sequence Number. Used for crash recovery.
* FreeSpaceOffset (uint16): Byte offset pointing to the start of unallocated space.
* SlotCount (uint16): Total number of slots current in use on this page.
* Flags (uint8): 0x01 = Data Page, 0x02 = Index Page, 0x03 = Overflow Page.
* Reserved (7 bytes): Padded for alignment.

## The Slot Mechanism
To prevent fragmented data files, rows are written from the very end of the 4KB page moving backwards. The Slot Array is written from the front of the page moving forward.

* A Slot entry consists of a TupleOffset (uint16) and a TupleLength (uint16).
* When a row is updated or replaced with a different length, you only update the Slot pointer. The physical data address within the page doesn't break external references.

## 2. Multi-Version Concurrency Control (MVCC) Design
To ensure multi-user operation without blocking reads while writes occur, the engine uses Append-Only MVCC. Rows are never modified in place.
## Tuple (Row) Binary Header Meta-Data
Every data payload written into a page must be prepended with this fixed 20-byte MVCC header:

| Field Name | Data Type | Byte Size | Description |
|---|---|---|---|
| TxCreated | uint64 | 8 Bytes | The Transaction ID that inserted this row. |
| TxDeleted | uint64 | 8 Bytes | The Transaction ID that deleted/superseded this row (0 if active). |
| TxPointer | uint64 | 8 Bytes | Byte offset pointer to the older version of this row (Rollback chain). |

## Isolation Logic Rules for Coding Agents
When an agent writes the engine's reading loop, it must enforce these filtering constraints:

   1. A transaction with ID $T_{read}$ can see a tuple if and only if:
   * $TxCreated \le T_{read}$ AND (TxCreated is committed).
      * $TxDeleted > T_{read}$ OR TxDeleted is uncommitted/zero.
   2. If an agent writes an update statement, it must execute a Delete (set $TxDeleted = T_{current}$) followed by an Insert of a brand new tuple (set $TxCreated = T_{current}$).

## 3. Real-Time Network Wire Protocol (Custom TCP)
To maximize throughput and bypass standard HTTP network parsing overhead, clients interact via a binary protocol over TCP.
## Frame Structure

+-------------------------------------------------------------+

| Magic Byte (1B) | Payload Length (4B) | Command Code (1B) | Payload |
+-------------------------------------------------------------+


* Magic Byte (1 Byte): Always 0x4E (ASCII 'N' for Nebula). Prevents corrupted/garbage network noise from being processed.
* Payload Length (4 Bytes): uint32 Big-Endian encoding specifying the length of the remaining command packet.
* Command Code (1 Byte):
* 0x01 = BEGIN TRANSACTION
   * 0x02 = WRITE TUPLE
   * 0x03 = READ TUPLE
   * 0x04 = SUBSCRIBE DELTAS (Enters real-time push streaming mode)
   * 0x05 = COMMIT TRANSACTION

------------------------------
## PART 3: Low-Level Reference Implementation (The Foundation Shell)
Provide this exact codebase boilerplate directly to your AI agent. It implements the unbuffered disk engine layout and structural memory setup required to bypass Go’s runtime performance hits.

package main
import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"sync"
	"syscall"
)
const (
	PageSize       = 4096
	PageHeaderSize = 24
	SlotSize       = 4
)
// PageHeader maps out the 24-byte layout directly over memory slicestype PageHeader struct {
	PageLSN         uint64
	FreeSpaceOffset uint16
	SlotCount       uint16
	PageType        uint8
}
// DiskEngine handles raw direct-to-disk system I/O bypassing operating system page cachestype DiskEngine struct {
	mu   sync.RWMutex
	file *os.File
}
// OpenDiskEngine initializes a database file using direct low-level I/O system callsfunc OpenDiskEngine(path string) (*DiskEngine, error) {
	// O_SYNC ensures that writes are physically flushed to the silicon platter before returning
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_SYNC, 0666)
	if err != nil {
		return nil, fmt.Errorf("failed to open database file: %w", err)
	}
	return &DiskEngine{file: file}, nil
}
// ReadPage reads a raw 4KB block from disk into a managed byte slicefunc (d *DiskEngine) ReadPage(pageID uint64) ([]byte, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	page := make([]byte, PageSize)
	offset := int64(pageID * PageSize)

	_, err := d.file.ReadAt(page, offset)
	if err != nil {
		return nil, err
	}
	return page, nil
}
// WritePage writes a raw 4KB block directly down to physical disk sector storagefunc (d *DiskEngine) WritePage(pageID uint64, pageContent []byte) error {
	if len(pageContent) != PageSize {
		return errors.New("malformed write payload: pageContent must be exactly 4096 bytes")
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	offset := int64(pageID * PageSize)
	_, err := d.file.WriteAt(pageContent, offset)
	if err != nil {
		return err
	}

	// Double-enforce hardware cache commitment via POSIX Fdatasync
	return syscall.Fdatasync(int(d.file.Fd()))
}
// SerializeHeader packs structured headers directly down into byte-slots safelyfunc SerializeHeader(h PageHeader, dest []byte) {
	binary.BigEndian.PutUint64(dest[0:8], h.PageLSN)
	binary.BigEndian.PutUint16(dest[8:10], h.FreeSpaceOffset)
	binary.BigEndian.PutUint16(dest[10:12], h.SlotCount)
	dest[12] = h.PageType
}
// DeserializeHeader unpacks binary stream states back into structures func DeserializeHeader(src []byte) PageHeader {
	return PageHeader{
		PageLSN:         binary.BigEndian.Uint64(src[0:8]),
		FreeSpaceOffset: binary.BigEndian.Uint16(src[8:10]),
		SlotCount:       binary.BigEndian.Uint16(src[10:12]),
		PageType:        src[12],
	}
}
func main() {
	fmt.Println("Project Nebula Storage Kernel Initiated Successfully.")
}

------------------------------
## PART 4: AI Agent Orchestration Prompts
To prevent your AI agents from hallucinating or losing focus, run your codebase build systematically through these exact prompts.
## Prompt 1: Initial System Handshake (Execute First)

"You are an expert systems engineer specializing in low-level Go implementation. We are building a database engine from scratch using zero external libraries or frameworks. Analyze the provided Architecture Specifications and Reference Shell code. Acknowledge that you understand that memory management must be explicitly continuous using slices, row tracking must use Slotted-Pages, and no global strings or external framing tools are permitted. Do not write new code yet; confirm your structural baseline."

## Prompt 2: Core Page Engineering System (Execute Second)

"Using the provided structure baseline, implement the fully automated slotted-page data manipulation logic. Write functions inside the DiskEngine context: InsertRow(page []byte, rowData []byte) (slotID uint16, err error). Ensure your header calculations update FreeSpaceOffset forward and write the row backwards from the bottom array bounds (4096). Handle conditions returning a distinct 'Page Full Error' if the slot array tracking pointer collides with the row tracking allocation space."

## Prompt 3: The Transaction Engine (Execute Third)

"Build the Transaction and MVCC engine. Create a central TxManager maintaining an active globally incrementing uint64 counter. Add the 24-byte MVCC transaction header prefix logic to rows inserted into pages. Provide a transaction filtering loop function FetchVisibleRow(page []byte, currentTxID uint64) ([]byte, error) adhering strictly to the isolation rules where deleted data blocks from uncommitted snapshots remain visible to earlier workers."

## Prompt 4: Real-time Multiplexing Network Core (Execute Fourth)

"Write the network routing architecture. Implement a non-blocking TCP server using the custom Length-Prefix Framing protocol over a raw Go net.Listener. Establish a central Pub/Sub multiplexer utilizing safe channel broadcasts (chan []byte) that stream data changes in real time. If a user issues a subscription write frame command, register their active TCP network pipeline context and continuously pump binary change deltas directly down to their connected sockets."

Would you like to refine the indexing mechanism (B+Tree vs LSM) to align with specific data access patterns, or should we design the client library interface next to test this engine architecture?

