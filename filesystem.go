package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

const (
	runtimeRoot  = "/var/lib/myruntime"
	imageDir     = runtimeRoot + "/images"
	containerDir = runtimeRoot + "/containers"
)

type ContainerFS struct {
	ContainerID string
	ImageName   string
	LowerDir    string
	UpperDir    string
	WorkDir     string
	MergedDir   string
}

// NewContainerFS creates a new container filesystem manager
func NewContainerFS(containerID, imageName string) (*ContainerFS, error) {
	fmt.Printf("[fs] Creating filesystem for container %s with image %s\n", containerID, imageName)

	fs := &ContainerFS{
		ContainerID: containerID,
		ImageName:   imageName,
		LowerDir:    filepath.Join(imageDir, imageName),
		UpperDir:    filepath.Join(containerDir, containerID, "upper"),
		WorkDir:     filepath.Join(containerDir, containerID, "work"),
		MergedDir:   filepath.Join(containerDir, containerID, "merged"),
	}

	// Check if image exists
	if _, err := os.Stat(fs.LowerDir); os.IsNotExist(err) {
		return nil, fmt.Errorf("image %s not found at %s", imageName, fs.LowerDir)
	}

	fmt.Printf("[fs] Paths:\n")
	fmt.Printf("  Lower:  %s\n", fs.LowerDir)
	fmt.Printf("  Upper:  %s\n", fs.UpperDir)
	fmt.Printf("  Work:   %s\n", fs.WorkDir)
	fmt.Printf("  Merged: %s\n", fs.MergedDir)

	return fs, nil
}

// Setup prepares the container filesystem with overlayfs
func (fs *ContainerFS) Setup() error {
	fmt.Println("[fs] Setting up container filesystem...")

	// TODO: YOUR CODE HERE
	// 1. Create upper, work, and merged directories
	//    Use: os.MkdirAll(path, 0755)
	fmt.Println("Creating upper, work, merged directories")
	if err := os.MkdirAll(fs.UpperDir, 0755); err != nil {
		return fmt.Errorf("failed to create upper dir: %w", err)
	}
	if err := os.MkdirAll(fs.WorkDir, 0755); err != nil {
		return fmt.Errorf("failed to create work dir: %w", err)
	}
	if err := os.MkdirAll(fs.MergedDir, 0755); err != nil {
		return fmt.Errorf("failed to create merged dir: %w", err)
	}
	fmt.Println("Successfully created upper, work, merged directories")

	// 2. Mount overlayfs
	//    Format: "lowerdir=%s,upperdir=%s,workdir=%s"
	//    Use: syscall.Mount("overlay", mergedDir, "overlay", 0, options)
	fmt.Println("Mounting overlayfs")
	if err := syscall.Mount("overlay", fs.MergedDir, "overlay", 0, fmt.Sprintf("lowerdir=%s,upperdir=%s,workdir=%s", fs.LowerDir, fs.UpperDir, fs.WorkDir)); err != nil {
		return fmt.Errorf("failed to mount overlayfs: %w", err)
	}
	fmt.Println("Successfully mounted overlayfs")

	// 3. Create essential directories inside merged: proc, sys, dev, tmp
	//    Use: os.MkdirAll(filepath.Join(fs.MergedDir, "proc"), 0755)
	fmt.Println("Creating essential directories inside merged")
	if err := os.MkdirAll(filepath.Join(fs.MergedDir, "proc"), 0755); err != nil {
		return fmt.Errorf("failed to create proc dir: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(fs.MergedDir, "sys"), 0755); err != nil {
		return fmt.Errorf("failed to create sys dir: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(fs.MergedDir, "dev"), 0755); err != nil {
		return fmt.Errorf("failed to create dev dir: %w", err)
	}
	if err := os.MkdirAll(filepath.Join(fs.MergedDir, "tmp"), 0755); err != nil {
		return fmt.Errorf("failed to create tmp dir: %w", err)
	}
	fmt.Println("Successfully created essential directories")

	fmt.Println("[fs] Container filesystem setup complete")
	return nil
}

// MountProc mounts /proc inside the container
// Proc file system (procfs) is a virtual file system created on the fly when the system boots
// and is dissolved at the time of system shutdown. It contains useful information about the processes
// that are currently running, it is regarded as a control and information center for the kernel. The
// proc file system also provides a communication medium between kernel space and user space.
func (fs *ContainerFS) MountProc() error {
	procPath := filepath.Join(fs.MergedDir, "proc")
	fmt.Printf("[fs] Mounting /proc at %s\n", procPath)

	if err := syscall.Mount("proc", procPath, "proc", 0, ""); err != nil {
		return fmt.Errorf("proc mount failed: %w", err)
	}
	fmt.Println("Successfully mounted /proc")

	return nil
}

// MountSys mounts /sys inside the container
func (fs *ContainerFS) MountSys() error {
	sysPath := filepath.Join(fs.MergedDir, "sys")
	fmt.Printf("[fs] Mounting /sys at %s\n", sysPath)

	// TODO: YOUR CODE HERE
	// Use: syscall.Mount("sysfs", sysPath, "sysfs", 0, "")
	if err := syscall.Mount("sysfs", sysPath, "sysfs", 0, ""); err != nil {
		return fmt.Errorf("sys mount failed: %w", err)
	}
	fmt.Println("Successfully mounted /sys")

	return nil
}

// SetupDevices creates essential device nodes
func (fs *ContainerFS) SetupDevices() error {
	devPath := filepath.Join(fs.MergedDir, "dev")
	fmt.Printf("[fs] Setting up devices at %s\n", devPath)

	// Mount tmpfs on /dev
	if err := syscall.Mount("tmpfs", devPath, "tmpfs", 0, ""); err != nil {
		return fmt.Errorf("dev tmpfs mount failed: %w", err)
	}

	// Create basic device nodes
	devices := []struct {
		name  string
		mode  uint32
		major uint32
		minor uint32
	}{
		{"null", syscall.S_IFCHR | 0666, 1, 3},
		{"zero", syscall.S_IFCHR | 0666, 1, 5},
		{"random", syscall.S_IFCHR | 0666, 1, 8},
		{"urandom", syscall.S_IFCHR | 0666, 1, 9},
	}

	for _, dev := range devices {
		path := filepath.Join(devPath, dev.name)
		devNum := int((dev.major << 8) | dev.minor)

		if err := syscall.Mknod(path, dev.mode, devNum); err != nil {
			// Device creation might fail - that's okay
			fmt.Printf("[fs] Warning: failed to create %s: %v\n", dev.name, err)
		}
	}

	fmt.Println("[fs] Devices setup complete")
	return nil
}

// PivotRoot changes the root filesystem to the container's filesystem
func (fs *ContainerFS) PivotRoot() error {
	fmt.Printf("[fs] Pivoting root to %s\n", fs.MergedDir)

	// 1. Create .pivot_root directory inside merged
	oldRoot := filepath.Join(fs.MergedDir, ".pivot_root")
	if err := os.MkdirAll(oldRoot, 0700); err != nil {
		return fmt.Errorf("failed to create .pivot_root directory: %w", err)
	}
	fmt.Printf("[fs] Created .pivot_root at %s\n", oldRoot)

	// 2. Call pivot_root
	if err := syscall.PivotRoot(fs.MergedDir, oldRoot); err != nil {
		return fmt.Errorf("pivot_root failed: %w", err)
	}
	fmt.Println("[fs] pivot_root syscall succeeded")

	// 3. Change to new root
	if err := os.Chdir("/"); err != nil {
		return fmt.Errorf("chdir to / failed: %w", err)
	}
	fmt.Println("[fs] Changed directory to new root /")

	// 4. Unmount old root (path is now /.pivot_root)
	if err := syscall.Unmount("/.pivot_root", syscall.MNT_DETACH); err != nil {
		return fmt.Errorf("unmount old root failed: %w", err)
	}
	fmt.Println("[fs] Unmounted old root")

	// 5. Remove old root directory
	if err := os.RemoveAll("/.pivot_root"); err != nil {
		return fmt.Errorf("failed to remove .pivot_root: %w", err)
	}
	fmt.Println("[fs] Removed .pivot_root directory")

	fmt.Println("[fs] PivotRoot complete - now in isolated filesystem!")
	return nil
}
