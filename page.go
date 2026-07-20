package nebula

import (
	"encoding/binary"
)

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
