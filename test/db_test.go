package test

import (
	"bytes"
	"errors"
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

// TestPage_InsertAndGetRow verifies data storage and lookup bounds logic on the page buffer.
func TestPage_InsertAndGetRow(t *testing.T) {
	buf := make([]byte, nebula.PageSize)
	nebula.InitPage(buf, 0x01) // Init data page

	row1 := []byte("first_data_record")
	row2 := []byte("another_longer_database_tuple")
	row3 := []byte("short")

	// Insert rows
	s1, err := nebula.InsertRow(buf, row1)
	if err != nil {
		t.Fatalf("failed to insert row 1: %v", err)
	}
	s2, err := nebula.InsertRow(buf, row2)
	if err != nil {
		t.Fatalf("failed to insert row 2: %v", err)
	}
	s3, err := nebula.InsertRow(buf, row3)
	if err != nil {
		t.Fatalf("failed to insert row 3: %v", err)
	}

	// Verify logical slot IDs assigned sequentially
	if s1 != 0 || s2 != 1 || s3 != 2 {
		t.Errorf("incorrect slot allocation order: got slots %d, %d, %d", s1, s2, s3)
	}

	// Retrieve rows and assert content parity
	r1, err := nebula.GetRow(buf, s1)
	if err != nil {
		t.Fatalf("failed to retrieve row 1: %v", err)
	}
	if !bytes.Equal(r1, row1) {
		t.Errorf("row 1 content mismatch: expected %q, got %q", row1, r1)
	}

	r2, err := nebula.GetRow(buf, s2)
	if err != nil {
		t.Fatalf("failed to retrieve row 2: %v", err)
	}
	if !bytes.Equal(r2, row2) {
		t.Errorf("row 2 content mismatch: expected %q, got %q", row2, r2)
	}

	r3, err := nebula.GetRow(buf, s3)
	if err != nil {
		t.Fatalf("failed to retrieve row 3: %v", err)
	}
	if !bytes.Equal(r3, row3) {
		t.Errorf("row 3 content mismatch: expected %q, got %q", row3, r3)
	}

	// Verify out-of-bounds slot lookup returns an error
	if _, err := nebula.GetRow(buf, 99); err == nil {
		t.Error("expected error retrieving out-of-bounds slot ID, got nil")
	}
}

// TestPage_FullCondition verifies page boundaries and collision limits.
func TestPage_FullCondition(t *testing.T) {
	buf := make([]byte, nebula.PageSize)
	nebula.InitPage(buf, 0x01)

	// Attempt to insert a record that fits
	largeRow := make([]byte, 2040)
	_, err := nebula.InsertRow(buf, largeRow)
	if err != nil {
		t.Fatalf("failed to insert first large record: %v", err)
	}

	// Attempt to insert a second large record that would exceed page space
	// (2000 + 2000 = 4000. Adding headers/slots pushes past 4096)
	_, err = nebula.InsertRow(buf, largeRow)
	if !errors.Is(err, nebula.ErrPageFull) {
		t.Errorf("expected error %v, got %v", nebula.ErrPageFull, err)
	}
}
