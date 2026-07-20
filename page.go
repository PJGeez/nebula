package nebula

import (
	"encoding/binary"
	"errors"
)

var ErrPageFull = errors.New("page full: slot array collided with tuple data space")

// PageHeader defines the 24-byte structured metadata at the beginning of each page.
type PageHeader struct {
	PageLSN         uint64 // Log Sequence Number for WAL replay and crash recovery.
	FreeSpaceOffset uint16 // Pointer to the start of unallocated space (decreases as tuples grow backward).
	SlotCount       uint16 // Total number of active/deleted slots in the page.
	PageType        uint8  // 0x01 = Data Page, 0x02 = Index Page, 0x03 = Overflow Page.
}

// SerializeHeader packs the PageHeader fields into the first 24 bytes of the destination slice.
func SerializeHeader(h PageHeader, dest []byte) {
	binary.BigEndian.PutUint64(dest[0:8], h.PageLSN)
	binary.BigEndian.PutUint16(dest[8:10], h.FreeSpaceOffset)
	binary.BigEndian.PutUint16(dest[10:12], h.SlotCount)
	dest[12] = h.PageType
	// Bytes 13 to 23 are left as 0-value padding to preserve the 24-byte header size.
}

// DeserializeHeader reads the first 24 bytes of a source page slice into a PageHeader struct.
func DeserializeHeader(src []byte) PageHeader {
	return PageHeader{
		PageLSN:         binary.BigEndian.Uint64(src[0:8]),
		FreeSpaceOffset: binary.BigEndian.Uint16(src[8:10]),
		SlotCount:       binary.BigEndian.Uint16(src[10:12]),
		PageType:        src[12],
	}
}

// SetSlot serializes a slot's physical file layout pointers at a logical slot index in the page.
func SetSlot(page []byte, slotIndex uint16, offset uint16, length uint16) {
	start := PageHeaderSize + int(slotIndex)*SlotSize
	binary.BigEndian.PutUint16(page[start:start+2], offset)
	binary.BigEndian.PutUint16(page[start+2:start+4], length)
}

// GetSlot deserializes a slot's offset and length from a logical slot index in the page.
func GetSlot(page []byte, slotIndex uint16) (offset uint16, length uint16) {
	start := PageHeaderSize + int(slotIndex)*SlotSize
	offset = binary.BigEndian.Uint16(page[start : start+2])
	length = binary.BigEndian.Uint16(page[start+2 : start+4])
	return offset, length
}

// InitPage prepares a raw byte slice to act as an empty slotted page of a given type.
// A fresh page starts with FreeSpaceOffset at PageSize (4096) and SlotCount = 0
func InitPage(page []byte, pageType uint8) {
	h := PageHeader{
		PageLSN:         0,
		FreeSpaceOffset: uint16(len(page)),
		SlotCount:       0,
		PageType:        pageType,
	}
	SerializeHeader(h, page)
}

// InsertRow appends a row data payload to the page, writing it backwards from the bottom
// and updating the forward-growing slot array.
// Calculate current slot array end boundary
// Adding one slot takes SlotSize bytes
// Calculate target offset where the row will start (growing backward from FreeSpaceOffset)
// Check if slot array and row data collide in the page free space
// Copy the row data to the page, Set the new slot mapping
func InsertRow(page []byte, rowData []byte) (slotID uint16, err error) {
	h := DeserializeHeader(page)

	slotArrayEnd := PageHeaderSize + int(h.SlotCount)*SlotSize
	newSlotArrayEnd := slotArrayEnd + SlotSize

	targetOffset := int(h.FreeSpaceOffset) - len(rowData)

	if targetOffset < newSlotArrayEnd {
		return 0, ErrPageFull
	}

	copy(page[targetOffset:h.FreeSpaceOffset], rowData)
	SetSlot(page, h.SlotCount, uint16(targetOffset), uint16(len(rowData)))

	h.FreeSpaceOffset = uint16(targetOffset)
	h.SlotCount++
	SerializeHeader(h, page)

	return h.SlotCount - 1, nil
}

// GetRow retrieves a read-only slice containing the row payload corresponding to slotID.
func GetRow(page []byte, slotID uint16) ([]byte, error) {
	h := DeserializeHeader(page)
	if slotID >= h.SlotCount {
		return nil, errors.New("slot ID out of bounds")
	}

	offset, length := GetSlot(page, slotID)
	// Check for empty slots or deleted slots (represented by length = 0 or offset = 0)
	if length == 0 {
		return nil, errors.New("referenced slot contains no data (deleted/empty)")
	}

	// Double-check offset bounds safety
	if int(offset)+int(length) > len(page) {
		return nil, errors.New("slot offset metadata out of page bounds")
	}

	return page[offset : offset+length], nil
}
