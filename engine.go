package nebula

import (
	//"encoding/base64"
	"errors"
	"fmt"
	"os"
	"sync"
	"syscall"
)

const (
	PageSize = 4096
	PageHeaderSize = 24
	SlotSize = 4
)

type DiskEngine struct {
	mu sync.RWMutex
	file *os.File
}


//instantiates or opens the database file
func OpenDiskEngine(path string) (*DiskEngine, error){
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_SYNC, 0666)
	if err != nil {
		return nil, fmt.Errorf("unable to open the database file: %w", err)
	}

	return &DiskEngine{file:file}, nil
}


//reading the Pages of 4KB
func (d *DiskEngine)ReadPage(pageID uint64)([]byte, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	page := make([]byte, PageSize)
	offset := int64(pageID* PageSize)

	_, err := d.file.ReadAt(page, offset)
	if err!=nil{
		return nil, err
	}

	return page, nil
}


//WritePage commits the raw 4KB page to disk and forces the hardware controller flush
func (d *DiskEngine)WritePage(pageID uint64, pageContent []byte)(error) {
	if len(pageContent) != PageSize {
		return errors.New("malformed write payload: pageContent must be exactly 4096 bytes")
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	offset := int64(pageID* PageSize)
	_, err := d.file.WriteAt(pageContent, offset)
	if err != nil{
		return err
	}

	return syscall.Fdatasync(int(d.file.Fd()))
}

func (d *DiskEngine) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.file.Close()

}