package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage:")
		fmt.Println("  go run . run <image> <command>")
		fmt.Println("Example:")
		fmt.Println("  sudo go run . run alpine /bin/sh")
		os.Exit(1)
	}

	switch os.Args[1] {
	case "run":
		if len(os.Args) < 4 {
			fmt.Println("Usage: go run . run <image> <command>")
			fmt.Println("Example: sudo go run . run alpine /bin/sh")
			os.Exit(1)
		}
		parent()
	case "child":
		child()
	default:
		fmt.Printf("Unknown command: %s\n", os.Args[1])
		os.Exit(1)
	}
}

func parent() {
	imageName := os.Args[2]
	command := os.Args[3:]

	// Generate unique container ID
	containerID := fmt.Sprintf("container-%d", time.Now().Unix())

	fmt.Printf("\n=== STARTING CONTAINER ===\n")
	fmt.Printf("Container ID: %s\n", containerID)
	fmt.Printf("Image: %s\n", imageName)
	fmt.Printf("Command: %v\n", command)
	fmt.Printf("=========================\n\n")

	// Prepare arguments for child process
	args := []string{"child", containerID, imageName}
	args = append(args, command...)

	cmd := exec.Command("/proc/self/exe", args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	// Create all namespaces
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags: syscall.CLONE_NEWUTS |   // Hostname
			syscall.CLONE_NEWPID |            // PID
			syscall.CLONE_NEWNS |             // Mount
			syscall.CLONE_NEWNET |            // Network (isolated for now)
			syscall.CLONE_NEWIPC,             // IPC
		Unshareflags: syscall.CLONE_NEWNS,
	}

	if err := cmd.Run(); err != nil {
		fmt.Printf("Container failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("\n=== CONTAINER EXITED ===")
}

func child() {
	containerID := os.Args[2]
	imageName := os.Args[3]
	command := os.Args[4:]

	fmt.Printf("\n[child] Container %s starting (PID: %d)\n", containerID, os.Getpid())

	// Setup cgroups first (before filesystem changes)
	fmt.Println("[child] Setting up cgroups...")
	if err := setupCgroups(containerID); err != nil {
		panic(fmt.Errorf("cgroup setup failed: %w", err))
	}

	// Create and setup container filesystem
	fmt.Println("[child] Creating filesystem manager...")
	fs, err := NewContainerFS(containerID, imageName)
	if err != nil {
		panic(fmt.Errorf("filesystem creation failed: %w", err))
	}

	fmt.Println("[child] Setting up filesystem...")
	if err := fs.Setup(); err != nil {
		panic(fmt.Errorf("filesystem setup failed: %w", err))
	}

	// Mount proc, sys, and setup devices BEFORE pivot
	if err := fs.MountProc(); err != nil {
		panic(fmt.Errorf("proc mount failed: %w", err))
	}

	if err := fs.MountSys(); err != nil {
		panic(fmt.Errorf("sys mount failed: %w", err))
	}

	if err := fs.SetupDevices(); err != nil {
		panic(fmt.Errorf("device setup failed: %w", err))
	}

	// Make all mounts private before pivot_root
	if err := syscall.Mount("", "/", "", syscall.MS_PRIVATE|syscall.MS_REC, ""); err != nil {
		panic(fmt.Errorf("remount private failed: %w", err))
	}

	// Pivot root into the container filesystem
	if err := fs.PivotRoot(); err != nil {
		panic(fmt.Errorf("pivot_root failed: %w", err))
	}

	// Set hostname
	fmt.Println("[child] Setting hostname...")
	if err := syscall.Sethostname([]byte(containerID)); err != nil {
		panic(fmt.Errorf("sethostname failed: %w", err))
	}

	// Execute user command
	fmt.Printf("[child] Executing command: %v\n\n", command)
	
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	
	// Set environment variables
	cmd.Env = []string{
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"HOSTNAME=" + containerID,
		"TERM=xterm",
	}

	if err := cmd.Run(); err != nil {
		fmt.Printf("Command failed: %v\n", err)
		os.Exit(1)
	}
}

func setupCgroups(containerID string) error {
	cgroupRoot := "/sys/fs/cgroup"
	containerCgroup := filepath.Join(cgroupRoot, containerID)

	// Create cgroup directory
	if err := os.MkdirAll(containerCgroup, 0755); err != nil {
		return fmt.Errorf("failed to create cgroup dir: %w", err)
	}

	// Limit processes to 50 (this usually works)
	pidsMax := filepath.Join(containerCgroup, "pids.max")
	if err := os.WriteFile(pidsMax, []byte("50"), 0644); err != nil {
		fmt.Printf("[cgroup] Warning: failed to set pids.max: %v\n", err)
	} else {
		fmt.Println("[cgroup] ✓ Process limit set: 50")
	}

	// Limit memory to 512MB (might not work in WSL2)
	memoryMax := filepath.Join(containerCgroup, "memory.max")
	if err := os.WriteFile(memoryMax, []byte("536870912"), 0644); err != nil {
		fmt.Printf("[cgroup] Warning: failed to set memory.max: %v\n", err)
	} else {
		fmt.Println("[cgroup] ✓ Memory limit set: 512MB")
	}

	// Limit CPU (might not work in WSL2)
	cpuMax := filepath.Join(containerCgroup, "cpu.max")
	if err := os.WriteFile(cpuMax, []byte("50000 100000"), 0644); err != nil {
		fmt.Printf("[cgroup] Warning: failed to set cpu.max: %v\n", err)
	} else {
		fmt.Println("[cgroup] ✓ CPU limit set: 50%")
	}

	// Add current process to cgroup
	cgroupProcs := filepath.Join(containerCgroup, "cgroup.procs")
	pid := fmt.Sprintf("%d", os.Getpid())
	if err := os.WriteFile(cgroupProcs, []byte(pid), 0644); err != nil {
		return fmt.Errorf("failed to add process to cgroup: %w", err)
	}

	fmt.Println("[cgroup] ✓ Process added to cgroup")
	return nil
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}