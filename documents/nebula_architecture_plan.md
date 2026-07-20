# Project Nebula: Architecture & Design Plan

This document outlines the engineering specifications, binary layouts, memory models, and implementation steps for building the pure Go database engine.

---

## 1. Storage & Slotted-Page Engine Layout

The storage layer organizes data into fixed-size **4096-byte (4KB)** pages.

### 1.1 Page Header Layout (24 Bytes)

We resolve the discrepancy in `init_doc.md` (which mentions a 20-byte layout with 7 reserved bytes, but defines a 24-byte header size in code). We will use a strict 24-byte header:

| Offset (Bytes) | Field Name | Data Type | Size (Bytes) | Description |
| --- | --- | --- | --- | --- |
| `0 - 7` | `PageLSN` | `uint64` | 8 | Log Sequence Number for write-ahead logging & recovery. |
| `8 - 9` | `FreeSpaceOffset` | `uint16` | 2 | Pointer to the beginning of the tuple space (grows backward from 4096). |
| `10 - 11` | `SlotCount` | `uint16` | 2 | Total number of slots current in use. |
| `12` | `PageType` | `uint8` | 1 | `0x01` = Data Page, `0x02` = Index Page, `0x03` = Overflow. |
| `13 - 23` | `Reserved` | `[11]byte` | 11 | Padding to align the header to exactly 24 bytes. |

### 1.2 Slot Array
- Starts immediately at offset `24`.
- Each slot is **4 bytes**:
  - `TupleOffset` (`uint16`, 2 bytes): Offset in the page where the tuple begins.
  - `TupleLength` (`uint16`, 2 bytes): Length of the tuple.
- Slot $i$ occupies bytes `[24 + 4*i : 28 + 4*i]`.

### 1.3 Page Free Space Calculation
At any point, the free space in the page resides between the end of the slot array and the start of the next tuple to be inserted.
- **Slot Array End**: $24 + 4 \times \text{SlotCount}$
- **Tuple Space Start**: `FreeSpaceOffset` (initially 4096, decreases as tuples are written backwards).
- **Available Space**: $\text{FreeSpaceOffset} - (24 + 4 \times \text{SlotCount})$
- To write a tuple of length $L$, we need a new slot (4 bytes) and space for the tuple ($L$ bytes). The write is valid if and only if:
  $$\text{FreeSpaceOffset} - (24 + 4 \times (\text{SlotCount} + 1)) \ge L$$

---

## 2. Multi-Version Concurrency Control (MVCC)

To support lock-free reads alongside writes, we append version headers directly to every tuple payload on disk.

### 2.1 Tuple Header (24 Bytes)
We resolve the "20-byte MVCC header" discrepancy in the text. Since `TxCreated`, `TxDeleted`, and `TxPointer` are all `uint64` (8 bytes each), the MVCC header is exactly **24 bytes**:

| Offset (Bytes) | Field Name | Data Type | Size (Bytes) | Description |
| --- | --- | --- | --- | --- |
| `0 - 7` | `TxCreated` | `uint64` | 8 | Transaction ID that inserted this tuple version. |
| `8 - 15` | `TxDeleted` | `uint64` | 8 | Transaction ID that deleted/superseded this tuple (0 if active). |
| `16 - 23` | `TxPointer` | `uint64` | 8 | File byte offset (`PageID * PageSize + TupleOffset`) pointing to the older version. |

### 2.2 Transaction Visibility Logic (Read Views)
To enforce Snapshot Isolation without storing transaction states indefinitely, the `TxManager` will maintain:
- A monotonic transaction counter (`nextTxID`).
- A thread-safe registry of currently active transactions.

When transaction $T_{\text{read}}$ starts, it captures a snapshot of active transaction IDs. This list of active IDs constitutes the `ReadView`.
Let $RV_{T}$ be the `ReadView` of transaction $T_{\text{read}}$ containing:
1. $T_{\text{read}}$: The ID of the reader.
2. $ActiveSet$: A set of transaction IDs that were active when $T_{\text{read}}$ started.

A transaction ID $T_{\text{x}}$ is considered **committed and visible** to $T_{\text{read}}$ if:
- $T_{\text{x}} = T_{\text{read}}$ (the transaction can see its own updates).
- $T_{\text{x}} < T_{\text{read}}$ AND $T_{\text{x}} \notin ActiveSet$.

#### Visibility Rules:
A tuple is visible to transaction $T_{\text{read}}$ if:
1. `TxCreated` is visible:
   - $\text{IsVisible}(TxCreated, RV) = \text{true}$
2. `TxDeleted` is NOT visible:
   - $TxDeleted = 0$ OR $\text{IsVisible}(TxDeleted, RV) = \text{false}$

---

## 3. Network & Custom TCP Framing Protocol

Communication over TCP will bypass HTTP layers. Every TCP packet uses a length-prefixed frame.

### 3.1 Packet Format

| Magic Byte (1B) | Payload Length (4B) | Command Code (1B) | Payload (Variable) |
| --- | --- | --- | --- |
| `0x4E` (ASCII 'N') | `uint32` (Big-Endian) | `uint8` | `[]byte` |

### 3.2 Commands
- `0x01` = `BEGIN TRANSACTION`
- `0x02` = `WRITE TUPLE` (Payload contains key, value, and target page/slot context)
- `0x03` = `READ TUPLE` (Payload contains target lookup params)
- `0x04` = `SUBSCRIBE DELTAS` (Hooks network socket to delta pub/sub system)
- `0x05` = `COMMIT TRANSACTION`

---

## 4. Implementation Phasing Strategy

We will proceed bottom-up:

```
[Phase 4: TCP Network & Pub/Sub Delta Engine]
       ▲
[Phase 3: Transaction Manager & MVCC Core]
       ▲
[Phase 2: Buffer Pool & Cache Replacement (Clock/LRU)]
       ▲
[Phase 1: Slotted-Page Storage Kernel (O_SYNC / syscall.Fdatasync)]
```

- **Phase 1**: Implement `DiskEngine`, slotted-page layout serialization/deserialization, raw tuple writing, slot offsets, header mutations, and crash-resilient page flushes.
- **Phase 2**: Add an In-Memory Buffer Pool with a GC-friendly Clock replacement policy to prevent out-of-memory errors and minimize allocation overhead.
- **Phase 3**: Build `TxManager`, MVCC versioned tuple wrapping, and visibility/filtering logic.
- **Phase 4**: Develop the custom TCP protocol parser, event loops, and real-time Pub/Sub network broadcaster.
