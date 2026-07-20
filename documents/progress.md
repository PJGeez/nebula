# Project Nebula: Progress Log

This document tracks the active phases, milestones, and gate exit criteria of the Project Nebula DBMS engine.

---

## Current Status Overview
- **Active Phase**: Phase 1 (Disk I/O & Slotted-Page Storage)
- **Overall Completion**: 5%

---

## Milestones Log

### Phase 0: Planning & Architectural Specification
* **Status**: Completed
* **Description**: Established slotted page parameters, resolved header/MVCC byte size discrepancies, designed snapshot-based `ReadView` visibility logic, and formulated the custom TCP framing format.
* **Unique Point Design**: Selected **Time-Travel Snapshot Queries & MVCC-Aware Delta Streaming** as the engine's core USP.

#### Phase 1: Disk I/O & Slotted-Page Storage
* **Status**: Completed
* **Subphase 1.1: Project Setup & Module Initialization** - Done
* **Subphase 1.2: Raw Disk Engine Implementation** - Done
* **Subphase 1.3: Slotted Page Layout & Serialization** - Done
* **Subphase 1.4: Slotted Page Row Data Insertion** - Done
* **Target**: Build `DiskEngine` utilizing direct low-level I/O (`O_SYNC`, `syscall.Fdatasync`) and slotted-page storage manager.
* **Gate Exit Condition**: Survival of simulated process crash (`os.Exit(1)`) mid-write without losing committed database pages.

#### Phase 2: Indexing & In-Memory Buffer Pool
* **Status**: Active
* **Subphase 2.1: Buffer Pool Manager with Clock Replacement** - Active
* **Subphase 2.2: Indexing Engine (B+Tree)** - Not Started
* **Target**: Eliminate full-table scans and prevent out-of-memory (OOM) crashes by manually swapping memory pages to disk.
* **Gate Exit Condition**: Zero memory allocations (0 allocs/op via Go benchmarks) during steady-state read/write index lookups.

### Phase 3: Transaction Management & MVCC Engine
* **Status**: Not Started
* **Target**: Isolation engine resolving transactional read-views and rollback chain traversal.

### Phase 4: Network Server & Pub/Sub Broadcast
* **Status**: Not Started
* **Target**: Length-prefixed custom TCP server with real-time delta propagation.
