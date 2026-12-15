package sys

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/config"
	"github.com/marcopiovanello/yt-dlp-web-ui/v4/server/internal"
	"golang.org/x/sys/unix"
)

// package containing fs related operation (unix only)

// FreeSpace gets the available Bytes writable to download directory.
//
// The statfs error used to be discarded: a wrong or not yet created
// download_path silently produced a bogus number (which the UI then showed as
// an absurd amount of free space) instead of reporting the failure.
func FreeSpace() (uint64, error) {
	path := config.Instance().Paths.DownloadPath
	if path == "" {
		path = "."
	}

	var stat unix.Statfs_t
	if err := unix.Statfs(path, &stat); err != nil {
		return 0, fmt.Errorf("statfs %s: %w", path, err)
	}

	bsize := uint64(stat.Bsize)
	if bsize == 0 {
		// some network filesystems only fill Frsize
		bsize = uint64(stat.Frsize)
	}
	if bsize == 0 {
		return 0, fmt.Errorf("statfs %s reported a zero block size", path)
	}

	return stat.Bavail * bsize, nil
}

// Build a directory tree started from the specified path using DFS.
// Then return the flattened tree represented as a list.
func DirectoryTree() (*[]string, error) {
	type Node struct {
		path     string
		children []Node
	}

	var (
		rootPath = config.Instance().Paths.DownloadPath

		stack     = internal.NewStack[Node]()
		flattened = make([]string, 0)
	)

	stack.Push(Node{path: rootPath})

	flattened = append(flattened, rootPath)

	for stack.IsNotEmpty() {
		current := stack.Pop().Value

		children, err := os.ReadDir(current.path)
		if err != nil {
			return nil, err
		}
		for _, entry := range children {
			var (
				childPath = filepath.Join(current.path, entry.Name())
				childNode = Node{path: childPath}
			)
			if entry.IsDir() {
				current.children = append(current.children, childNode)
				stack.Push(childNode)
				flattened = append(flattened, childNode.path)
			}
		}
	}
	return &flattened, nil
}
