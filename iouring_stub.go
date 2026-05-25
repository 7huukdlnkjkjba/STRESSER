// +build !linux

package main

import (
	"fmt"
	"syscall"
)

// IOuring represents an io_uring instance (stub for non-Linux)
type IOuring struct {}

// NewIOuring creates a new io_uring instance (stub for non-Linux)
func NewIOuring(entries uint32) (*IOuring, error) {
	return nil, fmt.Errorf("io_uring not supported on this platform")
}

// Close closes the io_uring instance (stub for non-Linux)
func (u *IOuring) Close() error {
	return nil
}

// Submit submits the entries to the kernel (stub for non-Linux)
func (u *IOuring) Submit() (int, error) {
	return 0, fmt.Errorf("io_uring not supported on this platform")
}

// GetSQE gets a submission queue entry (stub for non-Linux)
func (u *IOuring) GetSQE() interface{} {
	return nil
}

// PrepareSendUDP prepares a UDP send operation (stub for non-Linux)
func (u *IOuring) PrepareSendUDP(fd int, addr *syscall.SockaddrInet4, payload []byte) {
}

// Complete processes completion queue entries (stub for non-Linux)
func (u *IOuring) Complete() (int, error) {
	return 0, fmt.Errorf("io_uring not supported on this platform")
}

// UDPContext contains UDP specific context for io_uring (stub for non-Linux)
type UDPContext struct {
	fd      int
	addr    *syscall.SockaddrInet4
	payload []byte
}

// SetupUDPSocket sets up a UDP socket for io_uring (stub for non-Linux)
func SetupUDPSocket(addr string) (int, *syscall.SockaddrInet4, error) {
	return -1, nil, fmt.Errorf("io_uring not supported on this platform")
}

// AFXDPSocket represents an AF_XDP socket (stub for non-Linux)
type AFXDPSocket struct {}

// SetupAFXDPSocket sets up an AF_XDP socket (stub for non-Linux)
func SetupAFXDPSocket(ifname string, queueID int) (*AFXDPSocket, error) {
	return nil, fmt.Errorf("AF_XDP not supported on this platform")
}

// Close closes the AF_XDP socket (stub for non-Linux)
func (s *AFXDPSocket) Close() error {
	return nil
}

// Send sends data using AF_XDP (stub for non-Linux)
func (s *AFXDPSocket) Send(data []byte) (int, error) {
	return 0, fmt.Errorf("AF_XDP not supported on this platform")
}