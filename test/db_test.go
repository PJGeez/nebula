package test

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/PJGeez/nebula"
)

// TestDiskEngine_ReadWrite verifies that pages can be written and read back consistently,
// and enforces correct page sizes.
func TestDiskEngine_ReadWrite(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test.db")

	engine, err := nebula.OpenDiskEngine(dbPath)
	if err != nil {
		t.Fatalf("failed to open disk engine: %v", err)
	}
	defer engine.Close()

	// 1. Write an arbitrary page
	pageID := uint64(0)
	writeBuf := make([]byte, nebula.PageSize)
	for i := range writeBuf {
		writeBuf[i] = byte(i % 256)
	}

	if err := engine.WritePage(pageID, writeBuf); err != nil {
		t.Fatalf("failed to write page: %v", err)
	}

	// 2. Read it back and assert content parity
	readBuf, err := engine.ReadPage(pageID)
	if err != nil {
		t.Fatalf("failed to read page: %v", err)
	}

	if !bytes.Equal(writeBuf, readBuf) {
		t.Error("data read back from disk does not match written data")
	}

	// 3. Ensure malformed write payloads are rejected
	badBuf := make([]byte, nebula.PageSize-1)
	if err := engine.WritePage(1, badBuf); err == nil {
		t.Error("expected error when writing non-4096-byte page, got nil")
	}
}

// TestPageHeader_Serialization verifies struct mapping over binary buffers.
func TestPageHeader_Serialization(t *testing.T) {
	hOriginal := nebula.PageHeader{
		PageLSN:         0xDEADBEEFCAFEBABE,
		FreeSpaceOffset: 3042,
		SlotCount:       12,
		PageType:        0x01,
	}

	buf := make([]byte, nebula.PageSize)

	// Serialize
	nebula.SerializeHeader(hOriginal, buf)

	// Deserialize
	hDeserialized := nebula.DeserializeHeader(buf)

	// Assert equality
	if hDeserialized.PageLSN != hOriginal.PageLSN {
		t.Errorf("LSN mismatch: expected %d, got %d", hOriginal.PageLSN, hDeserialized.PageLSN)
	}
	if hDeserialized.FreeSpaceOffset != hOriginal.FreeSpaceOffset {
		t.Errorf("FreeSpaceOffset mismatch: expected %d, got %d", hOriginal.FreeSpaceOffset, hDeserialized.FreeSpaceOffset)
	}
	if hDeserialized.SlotCount != hOriginal.SlotCount {
		t.Errorf("SlotCount mismatch: expected %d, got %d", hOriginal.SlotCount, hDeserialized.SlotCount)
	}
	if hDeserialized.PageType != hOriginal.PageType {
		t.Errorf("PageType mismatch: expected %d, got %d", hOriginal.PageType, hDeserialized.PageType)
	}

	// Verify reserved bytes are untouched (remain 0)
	for i := 13; i < 24; i++ {
		if buf[i] != 0 {
			t.Errorf("reserved byte at offset %d is not zero: %d", i, buf[i])
		}
	}
}

// TestPage_SlotSerialization ensures slots do not overlap and write boundaries are preserved.
func TestPage_SlotSerialization(t *testing.T) {
	buf := make([]byte, nebula.PageSize)

	// Set slot values at indices 0 and 1
	nebula.SetSlot(buf, 0, 4000, 96)
	nebula.SetSlot(buf, 1, 3800, 200)

	// Get slot values and verify
	o0, l0 := nebula.GetSlot(buf, 0)
	if o0 != 4000 || l0 != 96 {
		t.Errorf("slot 0 mismatch: expected offset 4000 length 96, got offset %d length %d", o0, l0)
	}

	o1, l1 := nebula.GetSlot(buf, 1)
	if o1 != 3800 || l1 != 200 {
		t.Errorf("slot 1 mismatch: expected offset 3800 length 200, got offset %d length %d", o1, l1)
	}
}
